package lists

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/wzshiming/jumpway/route"
)

// Format is a format of lists, which a list names by Name: how the content of a file or of a download becomes what
// the list holds. A new format is one more Format, see RegisterFormat: nothing else of the package, of the config or
// of the routes names them.
type Format struct {
	// Name is the name of the format, made of lower-case letters, digits, "-" and "_".
	Name string
	// Options are the names of the options the format takes, which are its own to define: a list that gives it another
	// is refused, and the interfaces offer these.
	Options []string
	// New checks the values of the options a list gives the format and returns the Decoder of the content of that
	// list. It reads nothing: it is also how a config is checked.
	New func(options Options) (Decoder, error)
	// Detect, unless nil, tells how sure the format is that content, the whole of a file or of a download, is of it, see
	// FormatAuto: 0 when it is not, DetectSure when the content says so, and DetectLikely for its structure alone.
	Detect func(content []byte) int
}

// Decoder reads the content of a list, the whole of a file or of a download, from r into b. An entry it cannot read
// it leaves out and counts, see Builder.Entry; it fails for a content that is not of its format, or when r does, and
// the list then keeps what it held.
type Decoder func(r io.Reader, b *Builder) error

// Options are the options a list gives its format, by name: each has the values the config lists for it, one for an
// option written as a single value.
type Options map[string][]string

// Only reports the first option of o that is none of names, those the format takes.
func (o Options) Only(names ...string) error {
	for _, name := range slices.Sorted(maps.Keys(o)) {
		if slices.Contains(names, name) {
			continue
		}
		if len(names) == 0 {
			return fmt.Errorf("option %q is unknown: the format takes none", name)
		}
		return fmt.Errorf("option %q is unknown: the format takes %s", name, strings.Join(names, ", "))
	}
	return nil
}

// One returns the value of the option name, "" without it; an option with several values is an error.
func (o Options) One(name string) (string, error) {
	switch values := o[name]; len(values) {
	case 0:
		return "", nil
	case 1:
		return values[0], nil
	default:
		return "", fmt.Errorf("option %q takes one value, not %d", name, len(values))
	}
}

// Builder collects what a list holds while its content is decoded: domains and networks into Set, what a format holds
// besides them by AddCondition, and what it holds exceptions for into Except.
type Builder struct {
	set        route.SetBuilder
	conditions []route.Condition
	// except collects what is not of the list, nil until asked for.
	except *Builder
	// tally counts the entries of the content, see Entry.
	tally
	// format is the format the content is read in, as FormatAuto tells it.
	format string
}

// tally is how many entries of a content were read, ignored and skipped, see Builder.Entry.
type tally struct {
	read, ignored, skipped int
}

// Set is the domains and networks of the list, to add to.
func (b *Builder) Set() *route.SetBuilder { return &b.set }

// AddCondition adds the connections condition matches to the list: what a format holds that is neither a domain nor a
// network, as the ports or the whole rules of some, matched as they are rather than looked up.
func (b *Builder) AddCondition(condition route.Condition) {
	b.conditions = append(b.conditions, condition)
}

// Except is what is not of the list whatever it holds, its entries and its other sources included: the exceptions of the
// formats that have them, collected as the list is, into a Builder of their own.
func (b *Builder) Except() *Builder {
	if b.except == nil {
		b.except = &Builder{}
	}
	return b.except
}

// Entry counts one entry of the content: read when err is nil, which Entry reports, and left out otherwise, as
// ignored when err is of ignore and as skipped, not understood, when it is any other.
func (b *Builder) Entry(err error) bool {
	switch {
	case err == nil:
		b.read++
		return true
	case isIgnored(err):
		b.ignored++
	default:
		b.skipped++
	}
	return false
}

// isIgnored reports whether err is of ignore. It is apart from Entry so that what errors.As is given is not made for
// each entry read, which is most of them.
func isIgnored(err error) bool {
	var ignored ignoredError
	return errors.As(err, &ignored)
}

// ignore returns err as the reason an entry that is well written is left out: one that tells what a connection is not
// matched by, as a rule that hides a part of a page, one of a path, or one of a process. Entry counts it as ignored,
// which is no failure to read the list.
func ignore(err error) error {
	if err == nil {
		return nil
	}
	return ignoredError{err}
}

// ignoredError is an error of ignore.
type ignoredError struct{ error }

func (e ignoredError) Unwrap() error { return e.error }

// Text adds entry, written as one of FormatText, and counts it as Entry does: for the formats that wrap such entries.
// An entry that starts with "!" is an exception, added to Except.
func (b *Builder) Text(entry string) bool {
	if excepted, ok := cutException(entry); ok {
		return b.Entry(addEntry(&b.Except().set, excepted))
	}
	return b.Entry(addEntry(&b.set, entry))
}

// cutException returns entry without the "!" that makes it an exception, and whether it is one. A "!" followed by a
// space, or alone, starts a comment, as in the lists of Adblock Plus.
func cutException(entry string) (string, bool) {
	rest, ok := strings.CutPrefix(entry, "!")
	if !ok || rest == "" || rest[0] == ' ' || rest[0] == '\t' {
		return entry, false
	}
	return rest, true
}

// isComment reports whether a line of FormatText is a comment as a whole.
func isComment(line string) bool {
	_, excepted := cutException(line)
	return strings.HasPrefix(line, "!") && !excepted
}

// empty reports whether nothing was added.
func (b *Builder) empty() bool {
	return b == nil || b.set.Len() == 0 && len(b.conditions) == 0
}

// build returns the list of what was added: a Set, unless the format added conditions or exceptions of its own.
func (b *Builder) build() route.Condition {
	h := b.holding()
	if h.except != nil {
		return excepting{list: h.list, except: h.except}
	}
	return h.list
}

// holding is what a content holds: its list, and what it excepts apart, nil for nothing, which a Manager takes out of
// the whole list the content is of.
type holding struct {
	list, except route.Condition
}

// holding returns what was added, with what was excepted apart.
func (b *Builder) holding() holding {
	var list route.Condition = b.set.Build()
	if len(b.conditions) != 0 {
		list = route.Any(append([]route.Condition{list}, b.conditions...)...)
	}
	h := holding{list: list}
	if !b.except.empty() {
		h.except = b.except.build()
	}
	return h
}

// excepting is a list without its exceptions.
type excepting struct {
	list, except route.Condition
}

// Match asks the exceptions only of what the list holds. What they may hold once it is sniffed is not of the list yet.
func (e excepting) Match(ctx context.Context, env *route.Env, r *route.Request) route.Result {
	result := e.list.Match(ctx, env, r)
	if result != route.Yes {
		return result
	}
	switch e.except.Match(ctx, env, r) {
	case route.Yes:
		return route.No
	case route.Sniff:
		return route.Sniff
	}
	return route.Yes
}

// FormatText is the format of one entry per line, see decodeText.
const FormatText = "text"

var (
	formatsMu sync.RWMutex
	formats   = map[string]Format{FormatText: {Name: FormatText, New: newText, Detect: detectText}}
)

// RegisterFormat makes format the format of the lists that name it. It panics on a name that is taken or is none, and
// on a format without New.
func RegisterFormat(format Format) {
	formatsMu.Lock()
	defer formatsMu.Unlock()
	if _, ok := formats[format.Name]; ok || route.CheckListName(format.Name) != nil || format.New == nil {
		panic(fmt.Sprintf("lists: RegisterFormat of %q twice, without a name or without New", format.Name))
	}
	formats[format.Name] = format
}

// Formats are the names of the formats registered, sorted.
func Formats() []string {
	formatsMu.RLock()
	defer formatsMu.RUnlock()
	return slices.Sorted(maps.Keys(formats))
}

// FormatOf returns the format registered as name, FormatAuto for an empty one, which takes the options of all.
func FormatOf(name string) (Format, bool) {
	if name == "" {
		name = FormatAuto
	}
	formatsMu.RLock()
	format, ok := formats[name]
	formatsMu.RUnlock()
	if ok && name == FormatAuto {
		format.Options = autoOptions()
	}
	return format, ok
}

// newDecoder returns the Decoder of the format name, FormatText for an empty one, with options, or why there is none.
func newDecoder(name string, options Options) (Decoder, error) {
	format, ok := FormatOf(name)
	if !ok {
		return nil, fmt.Errorf("format %q is not a format, which are %s", name, strings.Join(Formats(), ", "))
	}
	name = format.Name
	decode, err := format.New(options)
	if only := options.Only(format.Options...); only != nil {
		err = only
	}
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", name, err)
	}
	if decode == nil {
		return nil, fmt.Errorf("format %s has no decoder", name)
	}
	return decode, nil
}

// maxLine is the longest line of a list read: a longer one fails the list, which is no list of entries then.
const maxLine = 1 << 20

// newText is Format.New of FormatText, which takes no options.
func newText(Options) (Decoder, error) { return decodeText, nil }

// decodeText reads a list of one entry per line, or several separated by commas, as the lists of domains and of
// networks that are published are written, and as no_proxy reads its files. What follows a "#" is a comment. An entry is
//
//   - an address or a CIDR, as 192.0.2.1 or 10.0.0.0/8;
//   - a domain, as example.com, which stands for itself and every domain under it, as do domain:example.com and
//     +.example.com;
//   - .example.com or *.example.com, the domains under example.com alone;
//   - full:example.com, that domain alone;
//   - a pattern with "*" elsewhere, as the routes write their domains, as time.*.com;
//   - keyword:google, the domains with that text anywhere in them;
//   - regexp:^ads[0-9]*\., the domains the regular expression matches, which is the whole of its line;
//   - any of them after "!", as !www.example.com, an exception: what it stands for is not of the list, whatever else
//     the list holds. A "!" followed by a space starts a comment.
//
// A domain is read in any case, and the attributes some lists give an entry, as "@ads" after it, are not read. An
// entry that is none of them is left out and counted.
func decodeText(r io.Reader, b *Builder) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), maxLine)
	for scanner.Scan() {
		// A line that holds no entry is not copied out of the buffer of scanner.
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 || raw[0] == '#' {
			continue
		}
		line := string(raw)
		if isComment(line) {
			continue
		}
		if strings.HasPrefix(strings.TrimPrefix(line, "!"), regexpPrefix) {
			// A regular expression may hold what separates the other entries, and what starts a comment unless a
			// space comes before.
			line, _, _ = strings.Cut(line, " #")
			b.Text(line)
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		for entry := range strings.SplitSeq(line, ",") {
			if entry = strings.TrimSpace(entry); entry != "" {
				b.Text(entry)
			}
		}
	}
	return scanner.Err()
}

const (
	regexpPrefix  = "regexp:"
	keywordPrefix = "keyword:"
)

// errNoEntry is why what is no entry of FormatText was not added.
var errNoEntry = errors.New("is no address, CIDR or domain")

// addEntry adds entry, of FormatText, to b.
func addEntry(b *route.SetBuilder, entry string) error {
	// The attributes of an entry say what it is listed for, not what it is.
	// Most entries have none, and are spared the fields.
	if strings.ContainsFunc(entry, unicode.IsSpace) {
		if fields := strings.Fields(entry); len(fields) > 1 && !slices.ContainsFunc(fields[1:], func(field string) bool { return !strings.HasPrefix(field, "@") }) {
			entry = fields[0]
		}
		entry = strings.TrimSpace(entry)
	}
	domains := b.Domains()
	if expr, ok := strings.CutPrefix(entry, regexpPrefix); ok {
		return domains.AddRegexp(expr)
	}
	if mayBePrefix(entry) {
		if prefix, err := route.ParsePrefix(entry); err == nil {
			return b.AddPrefix(prefix)
		}
	}
	entry = route.NormalizeDomain(entry)
	if keyword, ok := strings.CutPrefix(entry, keywordPrefix); ok {
		return domains.AddKeyword(keyword)
	}
	if exact, ok := strings.CutPrefix(entry, "full:"); ok {
		if strings.Contains(exact, "*") {
			return errNoEntry
		}
		return domains.AddPattern(exact)
	}
	if under, ok := cutAnyPrefix(entry, ".", "*."); ok && !strings.Contains(under, "*") {
		return domains.AddPattern("*." + under)
	}
	if both, ok := cutAnyPrefix(entry, "domain:", "+."); ok {
		entry = both
	}
	if strings.Contains(entry, "*") {
		return domains.AddPattern(entry)
	}
	if err := domains.AddPattern(entry); err != nil {
		return err
	}
	domains.AddUnder(entry)
	return nil
}

// mayBePrefix reports whether entry may be an address or a CIDR, as route.ParsePrefix reads them: one of IPv6 has a
// ":", and one of IPv4 is digits, dots and a "/" alone. A domain is so spared the errors of reading it as an address,
// which are made for each.
func mayBePrefix(entry string) bool {
	if strings.Contains(entry, ":") {
		return true
	}
	for i := range len(entry) {
		if c := entry[i]; c != '.' && c != '/' && (c < '0' || c > '9') {
			return false
		}
	}
	return entry != ""
}

// cutAnyPrefix returns s without the first of prefixes it starts with, and whether it starts with one.
func cutAnyPrefix(s string, prefixes ...string) (string, bool) {
	for _, prefix := range prefixes {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			return rest, true
		}
	}
	return s, false
}
