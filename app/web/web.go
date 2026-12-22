package web

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"

	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	"github.com/wzshiming/jumpway/app/web/route"
	"github.com/wzshiming/jumpway/app/web/services/authorization"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/app/web/services/diagnostics"
	"github.com/wzshiming/jumpway/app/web/services/geo"
	"github.com/wzshiming/jumpway/app/web/services/processes"
	"github.com/wzshiming/jumpway/app/web/services/stats"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/openapiui/v2/swaggerui"
)

// NewRuntimeHandler is the web UI of runtime, which applies the config in store, counts its traffic in registry,
// locates addresses with resolver and dials the latency and leak tests through prober.
func NewRuntimeHandler(store *config.Store, runtime api.Runtime, prober api.Prober, registry *metrics.Registry, resolver *geoip.Resolver) http.Handler {
	return NewHandler(
		configs.NewConfigsService(store, runtime),
		stats.NewStatsService(registry),
		processes.NewProcessesService(registry),
		geo.NewGeoService(resolver),
		authorization.NewPrivilegedService(store, authorization.System),
		diagnostics.NewDiagnosticsService(prober),
		metrics.NewHandler(registry),
	)
}

// NewHandler routes the web UI: the static app at /, the JSON API under /apis/, Swagger UI under /swaggerui/,
// Prometheus metrics at /metrics and pprof under /debug/pprof/. It refuses requests of other web sites, see guard.
func NewHandler(svc *configs.ConfigsService, statsSvc *stats.StatsService, processesSvc *processes.ProcessesService, geoSvc *geo.GeoService, privilegedSvc *authorization.PrivilegedService, diagnosticsSvc *diagnostics.DiagnosticsService, metricsHandler http.Handler) http.Handler {
	m := mux.NewRouter()
	routeDebug(m)
	routeSwagger(m)
	m.Handle("/metrics", metricsHandler)
	// The generated Router builds a zero-value service; register the injected instance here.
	apis := route.RouteConfigsService(mux.NewRouter(), svc)
	route.RouteStatsService(apis, statsSvc)
	route.RouteProcessesService(apis, processesSvc)
	route.RouteGeoService(apis, geoSvc)
	route.RoutePrivilegedService(apis, privilegedSvc)
	route.RouteDiagnosticsService(apis, diagnosticsSvc)
	// logRequests sits inside CompressHandler, to keep the message of an error as it was written, and outside
	// StripPrefix, to log the path as the client asked for it.
	m.PathPrefix("/apis/").Handler(handlers.CompressHandler(logRequests(http.StripPrefix("/apis", http.MaxBytesHandler(apis, 1<<20)))))
	m.PathPrefix("/").Handler(handlers.CompressHandler(cacheControl(http.FileServer(http.FS(staticsFS)))))
	return handlers.RecoveryHandler()(guard(m, func() string {
		address, err := svc.GetWebUI()
		if err != nil {
			return ""
		}
		return address.Host
	}))
}

// routeDebug serves the pprof profiles under /debug/pprof/.
func routeDebug(m *mux.Router) {
	m.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	m.HandleFunc("/debug/pprof/profile", pprof.Profile)
	m.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	m.HandleFunc("/debug/pprof/trace", pprof.Trace)
	m.PathPrefix("/debug/pprof/").Handler(http.HandlerFunc(pprof.Index))
}

// routeSwagger serves the Swagger UI and the API's OpenAPI spec under /swaggerui/.
func routeSwagger(m *mux.Router) {
	m.Handle("/swaggerui/openapi.json",
		http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			http.ServeContent(rw, r, "openapi.json", time.Time{}, bytes.NewReader(openapiJSON))
		}))
	m.PathPrefix("/swaggerui/").Handler(http.FileServer(http.FS(swaggerui.FS)))
}

// cacheControl caches Vite's content-hashed /assets/ forever and has everything else revalidated.
func cacheControl(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := "no-cache"
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			value = "public, max-age=31536000, immutable"
		}
		w.Header().Set("Cache-Control", value)
		files.ServeHTTP(&errorHeaders{ResponseWriter: w, encoding: w.Header().Get("Content-Encoding")}, r)
	})
}

// errorHeaders restores what FileServer's error path strips since Go 1.23: the encoding the compressing
// writer already committed to, and a Cache-Control that keeps errors out of caches.
type errorHeaders struct {
	http.ResponseWriter
	encoding string
}

func (e *errorHeaders) WriteHeader(code int) {
	if code >= http.StatusBadRequest {
		h := e.Header()
		h.Set("Cache-Control", "no-cache")
		if e.encoding != "" {
			h.Set("Content-Encoding", e.encoding)
		}
	}
	e.ResponseWriter.WriteHeader(code)
}

//go:embed openapi/openapi.json
var rawOpenAPI []byte

// openapiJSON is the generated spec with its base path moved under /apis/, where the API is served.
var openapiJSON = rewriteBase(rawOpenAPI)

// statics is built from app/web/ui (make -C app/web ui) and committed.
//
//go:embed statics
var staticsEmbed embed.FS

// staticsFS is the web UI, rooted at statics.
var staticsFS = mustSub(staticsEmbed, "statics")

// rewriteBase moves the spec's base path "/" to "/apis/".
func rewriteBase(spec []byte) []byte {
	return bytes.ReplaceAll(spec, []byte(`"/"`), []byte(`"/apis/"`))
}

// mustSub is fs.Sub for a directory embedded at build time, which can only fail on a broken build.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(fmt.Sprintf("web: embedded %s: %v", dir, err))
	}
	return sub
}
