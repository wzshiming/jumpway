package route

import (
	"context"
	"fmt"
	"path"
	"strings"
)

// compileProcess compiles the values of KindProcess: names of executables, or whole paths of them. Both are compared
// without regard to case, as Windows names its files, and a name matches with or without the ".exe" of Windows.
func compileProcess(values []string) (Condition, error) {
	names, paths := map[string]bool{}, map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("a process is named by its executable, as curl, or by its path, as /usr/bin/curl")
		}
		if strings.ContainsAny(value, `/\`) {
			paths[normalizePath(value)] = true
		} else {
			names[strings.ToLower(value)] = true
		}
	}
	return ConditionFunc(func(ctx context.Context, env *Env, r *Request) Result {
		process, ok := r.Process(ctx, env)
		if !ok {
			return No
		}
		if process.Path != "" && paths[normalizePath(process.Path)] {
			return Yes
		}
		name := strings.ToLower(process.Name)
		if process.Path != "" {
			name = strings.ToLower(path.Base(normalizePath(process.Path)))
		}
		return result(names[name] || names[strings.TrimSuffix(name, ".exe")] || names[strings.ToLower(process.Name)])
	}), nil
}

// normalizePath is path p with slashes for separators, in lower case.
func normalizePath(p string) string {
	return strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
}
