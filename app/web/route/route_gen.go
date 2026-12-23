// Code generated; DO NOT EDIT.
// file ./route/route_gen.go

package route

import (
	json "encoding/json"
	"fmt"
	ioutil "io/ioutil"
	http "net/http"

	mux "github.com/gorilla/mux"
	githubComWzshimingBoredClient "github.com/wzshiming/bored/client"
	githubComWzshimingJumpwayAppApi "github.com/wzshiming/jumpway/app/api"
	githubComWzshimingJumpwayAppAppapi "github.com/wzshiming/jumpway/app/appapi"
	githubComWzshimingJumpwayAppCaptureshare "github.com/wzshiming/jumpway/app/captureshare"
	githubComWzshimingJumpwayAppTraffic "github.com/wzshiming/jumpway/app/traffic"
	githubComWzshimingJumpwayAppWebServicesAuthorization "github.com/wzshiming/jumpway/app/web/services/authorization"
	githubComWzshimingJumpwayAppWebServicesConfigs "github.com/wzshiming/jumpway/app/web/services/configs"
	githubComWzshimingJumpwayAppWebServicesDiagnostics "github.com/wzshiming/jumpway/app/web/services/diagnostics"
	githubComWzshimingJumpwayAppWebServicesGeo "github.com/wzshiming/jumpway/app/web/services/geo"
	githubComWzshimingJumpwayAppWebServicesProcesses "github.com/wzshiming/jumpway/app/web/services/processes"
	githubComWzshimingJumpwayAppWebServicesStats "github.com/wzshiming/jumpway/app/web/services/stats"
	githubComWzshimingJumpwaySettings "github.com/wzshiming/jumpway/settings"
	githubComWzshimingJumpwaySettingsConfig "github.com/wzshiming/jumpway/settings/config"
)

// notFoundHandler Is the not found of handler
func notFoundHandler(w http.ResponseWriter, r *http.Request) {

	err := fmt.Errorf("Not found '%s %s'", r.Method, r.URL.Path)

	http.Error(w, err.Error(), 404)

}

// Router is all routing for package
// generated do not edit.
func Router() http.Handler {
	router := mux.NewRouter()

	// PrivilegedService Define the method scope
	var _privilegedService githubComWzshimingJumpwayAppWebServicesAuthorization.PrivilegedService
	RoutePrivilegedService(router, &_privilegedService)

	// ConfigsService Define the method scope
	var _configsService githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService
	RouteConfigsService(router, &_configsService)

	// DiagnosticsService Define the method scope
	var _diagnosticsService githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService
	RouteDiagnosticsService(router, &_diagnosticsService)

	// GeoService Define the method scope
	var _geoService githubComWzshimingJumpwayAppWebServicesGeo.GeoService
	RouteGeoService(router, &_geoService)

	// ProcessesService Define the method scope
	var _processesService githubComWzshimingJumpwayAppWebServicesProcesses.ProcessesService
	RouteProcessesService(router, &_processesService)

	// StatsService Define the method scope
	var _statsService githubComWzshimingJumpwayAppWebServicesStats.StatsService
	RouteStatsService(router, &_statsService)

	router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	return router
}

// RoutePrivilegedService is routing for PrivilegedService
func RoutePrivilegedService(router *mux.Router, _privilegedService *githubComWzshimingJumpwayAppWebServicesAuthorization.PrivilegedService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routePrivileged := router.PathPrefix("/privileged").Subrouter()
	if len(fs) != 0 {
		_routePrivileged.Use(fs...)
	}

	// Registered routing GET /privileged
	var __operationGetPrivileged http.Handler
	__operationGetPrivileged = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetPrivileged(_privilegedService, w, r)
	})
	_routePrivileged.Methods("GET").Path("").Handler(__operationGetPrivileged)

	// Registered routing PUT /privileged
	var __operationPutPrivileged http.Handler
	__operationPutPrivileged = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutPrivileged(_privilegedService, w, r)
	})
	_routePrivileged.Methods("PUT").Path("").Handler(__operationPutPrivileged)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// RouteConfigsService is routing for ConfigsService
func RouteConfigsService(router *mux.Router, _configsService *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routeConfigs := router.PathPrefix("/configs").Subrouter()
	if len(fs) != 0 {
		_routeConfigs.Use(fs...)
	}

	// Registered routing GET /configs/web-ui
	var __operationGetConfigsWebUI http.Handler
	__operationGetConfigsWebUI = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsWebUI(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/web-ui").Handler(__operationGetConfigsWebUI)

	// Registered routing PUT /configs/web-ui
	var __operationPutConfigsWebUI http.Handler
	__operationPutConfigsWebUI = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsWebUI(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/web-ui").Handler(__operationPutConfigsWebUI)

	// Registered routing GET /configs/udp
	var __operationGetConfigsUDP http.Handler
	__operationGetConfigsUDP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsUDP(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/udp").Handler(__operationGetConfigsUDP)

	// Registered routing PUT /configs/udp
	var __operationPutConfigsUDP http.Handler
	__operationPutConfigsUDP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsUDP(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/udp").Handler(__operationPutConfigsUDP)

	// Registered routing POST /configs/tun/explain
	var __operationPostConfigsTunExplain http.Handler
	__operationPostConfigsTunExplain = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsTunExplain(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/tun/explain").Handler(__operationPostConfigsTunExplain)

	// Registered routing GET /configs/tun
	var __operationGetConfigsTun http.Handler
	__operationGetConfigsTun = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsTun(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/tun").Handler(__operationGetConfigsTun)

	// Registered routing PUT /configs/tun
	var __operationPutConfigsTun http.Handler
	__operationPutConfigsTun = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsTun(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/tun").Handler(__operationPutConfigsTun)

	// Registered routing POST /configs/tproxy/explain
	var __operationPostConfigsTproxyExplain http.Handler
	__operationPostConfigsTproxyExplain = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsTproxyExplain(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/tproxy/explain").Handler(__operationPostConfigsTproxyExplain)

	// Registered routing GET /configs/tproxy
	var __operationGetConfigsTproxy http.Handler
	__operationGetConfigsTproxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsTproxy(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/tproxy").Handler(__operationGetConfigsTproxy)

	// Registered routing PUT /configs/tproxy
	var __operationPutConfigsTproxy http.Handler
	__operationPutConfigsTproxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsTproxy(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/tproxy").Handler(__operationPutConfigsTproxy)

	// Registered routing POST /configs/system-proxy/copy-commands
	var __operationPostConfigsSystemProxyCopyCommands http.Handler
	__operationPostConfigsSystemProxyCopyCommands = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsSystemProxyCopyCommands(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/system-proxy/copy-commands").Handler(__operationPostConfigsSystemProxyCopyCommands)

	// Registered routing GET /configs/system-proxy
	var __operationGetConfigsSystemProxy http.Handler
	__operationGetConfigsSystemProxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsSystemProxy(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/system-proxy").Handler(__operationGetConfigsSystemProxy)

	// Registered routing PUT /configs/system-proxy
	var __operationPutConfigsSystemProxy http.Handler
	__operationPutConfigsSystemProxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsSystemProxy(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/system-proxy").Handler(__operationPutConfigsSystemProxy)

	// Registered routing GET /configs/system-hosts
	var __operationGetConfigsSystemHosts http.Handler
	__operationGetConfigsSystemHosts = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsSystemHosts(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/system-hosts").Handler(__operationGetConfigsSystemHosts)

	// Registered routing GET /configs/status
	var __operationGetConfigsStatus http.Handler
	__operationGetConfigsStatus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsStatus(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/status").Handler(__operationGetConfigsStatus)

	// Registered routing PUT /configs/startup
	var __operationPutConfigsStartup http.Handler
	__operationPutConfigsStartup = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsStartup(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/startup").Handler(__operationPutConfigsStartup)

	// Registered routing POST /configs/rules
	var __operationPostConfigsRules http.Handler
	__operationPostConfigsRules = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsRules(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/rules").Handler(__operationPostConfigsRules)

	// Registered routing GET /configs/rules
	var __operationGetConfigsRules http.Handler
	__operationGetConfigsRules = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsRules(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/rules").Handler(__operationGetConfigsRules)

	// Registered routing GET /configs/routing
	var __operationGetConfigsRouting http.Handler
	__operationGetConfigsRouting = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsRouting(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/routing").Handler(__operationGetConfigsRouting)

	// Registered routing POST /configs/routes/trace
	var __operationPostConfigsRoutesTrace http.Handler
	__operationPostConfigsRoutesTrace = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsRoutesTrace(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/routes/trace").Handler(__operationPostConfigsRoutesTrace)

	// Registered routing GET /configs/raw
	var __operationGetConfigsRaw http.Handler
	__operationGetConfigsRaw = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsRaw(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/raw").Handler(__operationGetConfigsRaw)

	// Registered routing PUT /configs/raw
	var __operationPutConfigsRaw http.Handler
	__operationPutConfigsRaw = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsRaw(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/raw").Handler(__operationPutConfigsRaw)

	// Registered routing GET /configs/nodes
	var __operationGetConfigsNodes http.Handler
	__operationGetConfigsNodes = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsNodes(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/nodes").Handler(__operationGetConfigsNodes)

	// Registered routing PUT /configs/nodes
	var __operationPutConfigsNodes http.Handler
	__operationPutConfigsNodes = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsNodes(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/nodes").Handler(__operationPutConfigsNodes)

	// Registered routing PUT /configs/no-proxy
	var __operationPutConfigsNoProxy http.Handler
	__operationPutConfigsNoProxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsNoProxy(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/no-proxy").Handler(__operationPutConfigsNoProxy)

	// Registered routing GET /configs/no-proxy
	var __operationGetConfigsNoProxy http.Handler
	__operationGetConfigsNoProxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsNoProxy(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/no-proxy").Handler(__operationGetConfigsNoProxy)

	// Registered routing GET /configs/lists/status
	var __operationGetConfigsListsStatus http.Handler
	__operationGetConfigsListsStatus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsListsStatus(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/lists/status").Handler(__operationGetConfigsListsStatus)

	// Registered routing PUT /configs/lists
	var __operationPutConfigsLists http.Handler
	__operationPutConfigsLists = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsLists(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/lists").Handler(__operationPutConfigsLists)

	// Registered routing GET /configs/lists
	var __operationGetConfigsLists http.Handler
	__operationGetConfigsLists = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsLists(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/lists").Handler(__operationGetConfigsLists)

	// Registered routing PUT /configs/language
	var __operationPutConfigsLanguage http.Handler
	__operationPutConfigsLanguage = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsLanguage(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/language").Handler(__operationPutConfigsLanguage)

	// Registered routing PUT /configs/ip-location
	var __operationPutConfigsIPLocation http.Handler
	__operationPutConfigsIPLocation = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsIPLocation(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/ip-location").Handler(__operationPutConfigsIPLocation)

	// Registered routing GET /configs/ip-location
	var __operationGetConfigsIPLocation http.Handler
	__operationGetConfigsIPLocation = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsIPLocation(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/ip-location").Handler(__operationGetConfigsIPLocation)

	// Registered routing PUT /configs/ip
	var __operationPutConfigsIP http.Handler
	__operationPutConfigsIP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsIP(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/ip").Handler(__operationPutConfigsIP)

	// Registered routing GET /configs/ip
	var __operationGetConfigsIP http.Handler
	__operationGetConfigsIP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsIP(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/ip").Handler(__operationGetConfigsIP)

	// Registered routing GET /configs/fake-ip
	var __operationGetConfigsFakeIP http.Handler
	__operationGetConfigsFakeIP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsFakeIP(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/fake-ip").Handler(__operationGetConfigsFakeIP)

	// Registered routing PUT /configs/fake-ip
	var __operationPutConfigsFakeIP http.Handler
	__operationPutConfigsFakeIP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsFakeIP(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/fake-ip").Handler(__operationPutConfigsFakeIP)

	// Registered routing GET /configs/dns/hosts-files/status
	var __operationGetConfigsDNSHostsFilesStatus http.Handler
	__operationGetConfigsDNSHostsFilesStatus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsDNSHostsFilesStatus(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/dns/hosts-files/status").Handler(__operationGetConfigsDNSHostsFilesStatus)

	// Registered routing PUT /configs/dns
	var __operationPutConfigsDNS http.Handler
	__operationPutConfigsDNS = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsDNS(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/dns").Handler(__operationPutConfigsDNS)

	// Registered routing GET /configs/dns
	var __operationGetConfigsDNS http.Handler
	__operationGetConfigsDNS = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsDNS(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/dns").Handler(__operationGetConfigsDNS)

	// Registered routing GET /configs/defaults
	var __operationGetConfigsDefaults http.Handler
	__operationGetConfigsDefaults = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsDefaults(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/defaults").Handler(__operationGetConfigsDefaults)

	// Registered routing GET /configs/default-settings
	var __operationGetConfigsDefaultSettings http.Handler
	__operationGetConfigsDefaultSettings = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsDefaultSettings(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/default-settings").Handler(__operationGetConfigsDefaultSettings)

	// Registered routing PUT /configs/default-settings
	var __operationPutConfigsDefaultSettings http.Handler
	__operationPutConfigsDefaultSettings = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsDefaultSettings(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/default-settings").Handler(__operationPutConfigsDefaultSettings)

	// Registered routing PUT /configs/compatibility
	var __operationPutConfigsCompatibility http.Handler
	__operationPutConfigsCompatibility = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsCompatibility(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/compatibility").Handler(__operationPutConfigsCompatibility)

	// Registered routing GET /configs/compatibility
	var __operationGetConfigsCompatibility http.Handler
	__operationGetConfigsCompatibility = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsCompatibility(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/compatibility").Handler(__operationGetConfigsCompatibility)

	// Registered routing POST /configs/capture/share/preview
	var __operationPostConfigsCaptureSharePreview http.Handler
	__operationPostConfigsCaptureSharePreview = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsCaptureSharePreview(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/capture/share/preview").Handler(__operationPostConfigsCaptureSharePreview)

	// Registered routing GET /configs/capture/share
	var __operationGetConfigsCaptureShare http.Handler
	__operationGetConfigsCaptureShare = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsCaptureShare(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/capture/share").Handler(__operationGetConfigsCaptureShare)

	// Registered routing PUT /configs/capture/share
	var __operationPutConfigsCaptureShare http.Handler
	__operationPutConfigsCaptureShare = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsCaptureShare(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/capture/share").Handler(__operationPutConfigsCaptureShare)

	// Registered routing GET /configs/capture
	var __operationGetConfigsCapture http.Handler
	__operationGetConfigsCapture = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsCapture(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/capture").Handler(__operationGetConfigsCapture)

	// Registered routing PUT /configs/capture
	var __operationPutConfigsCapture http.Handler
	__operationPutConfigsCapture = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsCapture(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/capture").Handler(__operationPutConfigsCapture)

	// Registered routing GET /configs
	var __operationGetConfigs http.Handler
	__operationGetConfigs = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigs(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("").Handler(__operationGetConfigs)

	// Registered routing PUT /configs
	var __operationPutConfigs http.Handler
	__operationPutConfigs = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigs(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("").Handler(__operationPutConfigs)

	// Registered routing PUT /configs/rules/{name}
	var __operationPutConfigsRulesName http.Handler
	__operationPutConfigsRulesName = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsRulesName(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/rules/{name}").Handler(__operationPutConfigsRulesName)

	// Registered routing DELETE /configs/rules/{name}
	var __operationDeleteConfigsRulesName http.Handler
	__operationDeleteConfigsRulesName = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationDeleteConfigsRulesName(_configsService, w, r)
	})
	_routeConfigs.Methods("DELETE").Path("/rules/{name}").Handler(__operationDeleteConfigsRulesName)

	// Registered routing GET /configs/rules/{name}
	var __operationGetConfigsRulesName http.Handler
	__operationGetConfigsRulesName = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetConfigsRulesName(_configsService, w, r)
	})
	_routeConfigs.Methods("GET").Path("/rules/{name}").Handler(__operationGetConfigsRulesName)

	// Registered routing PUT /configs/modes/{mode}
	var __operationPutConfigsModesMode http.Handler
	__operationPutConfigsModesMode = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPutConfigsModesMode(_configsService, w, r)
	})
	_routeConfigs.Methods("PUT").Path("/modes/{mode}").Handler(__operationPutConfigsModesMode)

	// Registered routing POST /configs/lists/{name}/refresh
	var __operationPostConfigsListsNameRefresh http.Handler
	__operationPostConfigsListsNameRefresh = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsListsNameRefresh(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/lists/{name}/refresh").Handler(__operationPostConfigsListsNameRefresh)

	// Registered routing POST /configs/dns/{name}/hosts-files/refresh
	var __operationPostConfigsDNSNameHostsFilesRefresh http.Handler
	__operationPostConfigsDNSNameHostsFilesRefresh = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostConfigsDNSNameHostsFilesRefresh(_configsService, w, r)
	})
	_routeConfigs.Methods("POST").Path("/dns/{name}/hosts-files/refresh").Handler(__operationPostConfigsDNSNameHostsFilesRefresh)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// RouteDiagnosticsService is routing for DiagnosticsService
func RouteDiagnosticsService(router *mux.Router, _diagnosticsService *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routeDiagnostics := router.PathPrefix("/diagnostics").Subrouter()
	if len(fs) != 0 {
		_routeDiagnostics.Use(fs...)
	}

	// Registered routing GET /diagnostics/vias
	var __operationGetDiagnosticsVias http.Handler
	__operationGetDiagnosticsVias = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetDiagnosticsVias(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("GET").Path("/vias").Handler(__operationGetDiagnosticsVias)

	// Registered routing POST /diagnostics/udp
	var __operationPostDiagnosticsUDP http.Handler
	__operationPostDiagnosticsUDP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsUDP(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/udp").Handler(__operationPostDiagnosticsUDP)

	// Registered routing POST /diagnostics/latency
	var __operationPostDiagnosticsLatency http.Handler
	__operationPostDiagnosticsLatency = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsLatency(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/latency").Handler(__operationPostDiagnosticsLatency)

	// Registered routing POST /diagnostics/ipv6
	var __operationPostDiagnosticsIpv6 http.Handler
	__operationPostDiagnosticsIpv6 = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsIpv6(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/ipv6").Handler(__operationPostDiagnosticsIpv6)

	// Registered routing POST /diagnostics/ip
	var __operationPostDiagnosticsIP http.Handler
	__operationPostDiagnosticsIP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsIP(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/ip").Handler(__operationPostDiagnosticsIP)

	// Registered routing POST /diagnostics/exits
	var __operationPostDiagnosticsExits http.Handler
	__operationPostDiagnosticsExits = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsExits(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/exits").Handler(__operationPostDiagnosticsExits)

	// Registered routing POST /diagnostics/dns
	var __operationPostDiagnosticsDNS http.Handler
	__operationPostDiagnosticsDNS = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsDNS(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/dns").Handler(__operationPostDiagnosticsDNS)

	// Registered routing POST /diagnostics/bandwidth
	var __operationPostDiagnosticsBandwidth http.Handler
	__operationPostDiagnosticsBandwidth = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostDiagnosticsBandwidth(_diagnosticsService, w, r)
	})
	_routeDiagnostics.Methods("POST").Path("/bandwidth").Handler(__operationPostDiagnosticsBandwidth)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// RouteGeoService is routing for GeoService
func RouteGeoService(router *mux.Router, _geoService *githubComWzshimingJumpwayAppWebServicesGeo.GeoService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routeGeo := router.PathPrefix("/geo").Subrouter()
	if len(fs) != 0 {
		_routeGeo.Use(fs...)
	}

	// Registered routing GET /geo/status
	var __operationGetGeoStatus http.Handler
	__operationGetGeoStatus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetGeoStatus(_geoService, w, r)
	})
	_routeGeo.Methods("GET").Path("/status").Handler(__operationGetGeoStatus)

	// Registered routing GET /geo/sources
	var __operationGetGeoSources http.Handler
	__operationGetGeoSources = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetGeoSources(_geoService, w, r)
	})
	_routeGeo.Methods("GET").Path("/sources").Handler(__operationGetGeoSources)

	// Registered routing POST /geo
	var __operationPostGeo http.Handler
	__operationPostGeo = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationPostGeo(_geoService, w, r)
	})
	_routeGeo.Methods("POST").Path("").Handler(__operationPostGeo)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// RouteProcessesService is routing for ProcessesService
func RouteProcessesService(router *mux.Router, _processesService *githubComWzshimingJumpwayAppWebServicesProcesses.ProcessesService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routeProcesses := router.PathPrefix("/processes").Subrouter()
	if len(fs) != 0 {
		_routeProcesses.Use(fs...)
	}

	// Registered routing GET /processes/targets
	var __operationGetProcessesTargets http.Handler
	__operationGetProcessesTargets = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetProcessesTargets(_processesService, w, r)
	})
	_routeProcesses.Methods("GET").Path("/targets").Handler(__operationGetProcessesTargets)

	// Registered routing GET /processes
	var __operationGetProcesses http.Handler
	__operationGetProcesses = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetProcesses(_processesService, w, r)
	})
	_routeProcesses.Methods("GET").Path("").Handler(__operationGetProcesses)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// RouteStatsService is routing for StatsService
func RouteStatsService(router *mux.Router, _statsService *githubComWzshimingJumpwayAppWebServicesStats.StatsService, fs ...mux.MiddlewareFunc) *mux.Router {
	if router == nil {
		router = mux.NewRouter()
	}

	_routeStats := router.PathPrefix("/stats").Subrouter()
	if len(fs) != 0 {
		_routeStats.Use(fs...)
	}

	// Registered routing GET /stats/summary
	var __operationGetStatsSummary http.Handler
	__operationGetStatsSummary = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetStatsSummary(_statsService, w, r)
	})
	_routeStats.Methods("GET").Path("/summary").Handler(__operationGetStatsSummary)

	// Registered routing GET /stats
	var __operationGetStats http.Handler
	__operationGetStats = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationGetStats(_statsService, w, r)
	})
	_routeStats.Methods("GET").Path("").Handler(__operationGetStats)

	// Registered routing DELETE /stats
	var __operationDeleteStats http.Handler
	__operationDeleteStats = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationDeleteStats(_statsService, w, r)
	})
	_routeStats.Methods("DELETE").Path("").Handler(__operationDeleteStats)

	// Registered routing DELETE /stats/connections/{id}
	var __operationDeleteStatsConnectionsID http.Handler
	__operationDeleteStatsConnectionsID = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_operationDeleteStatsConnectionsID(_statsService, w, r)
	})
	_routeStats.Methods("DELETE").Path("/connections/{id}").Handler(__operationDeleteStatsConnectionsID)

	if router.NotFoundHandler == nil {
		router.NotFoundHandler = http.HandlerFunc(notFoundHandler)
	}
	return router
}

// _requestBodyAddress Parsing the body for of address
func _requestBodyAddress(w http.ResponseWriter, r *http.Request) (_address *githubComWzshimingJumpwaySettingsConfig.Address, err error) {

	defer r.Body.Close()

	var __address []byte
	__address, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__address, &_address)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyAll Parsing the body for of all
func _requestBodyAll(w http.ResponseWriter, r *http.Request) (_all *[]githubComWzshimingJumpwaySettingsConfig.List, err error) {

	defer r.Body.Close()

	var __all []byte
	__all, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__all, &_all)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyAssign Parsing the body for of assign
func _requestBodyAssign(w http.ResponseWriter, r *http.Request) (_assign *githubComWzshimingJumpwayAppCaptureshare.Assign, err error) {

	defer r.Body.Close()

	var __assign []byte
	__assign, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__assign, &_assign)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyCapture Parsing the body for of capture
func _requestBodyCapture(w http.ResponseWriter, r *http.Request) (_capture *githubComWzshimingJumpwaySettingsConfig.Capture, err error) {

	defer r.Body.Close()

	var __capture []byte
	__capture, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__capture, &_capture)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyConf Parsing the body for of conf
func _requestBodyConf(w http.ResponseWriter, r *http.Request) (_conf *githubComWzshimingJumpwaySettings.Settings, err error) {

	defer r.Body.Close()

	var __conf []byte
	__conf, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__conf, &_conf)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyDefaults Parsing the body for of defaults
func _requestBodyDefaults(w http.ResponseWriter, r *http.Request) (_defaults *githubComWzshimingJumpwaySettingsConfig.Defaults, err error) {

	defer r.Body.Close()

	var __defaults []byte
	__defaults, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__defaults, &_defaults)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyDNS Parsing the body for of dns
func _requestBodyDNS(w http.ResponseWriter, r *http.Request) (_dns *githubComWzshimingJumpwaySettings.DNSChange, err error) {

	defer r.Body.Close()

	var __dns []byte
	__dns, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__dns, &_dns)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyFakeIP Parsing the body for of fakeIP
func _requestBodyFakeIP(w http.ResponseWriter, r *http.Request) (_fakeIP *githubComWzshimingJumpwaySettingsConfig.FakeIP, err error) {

	defer r.Body.Close()

	var __fakeIP []byte
	__fakeIP, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__fakeIP, &_fakeIP)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestPathID Parsing the path for of id
func _requestPathID(w http.ResponseWriter, r *http.Request) (_id string, err error) {

	var _rawID = mux.Vars(r)["id"]
	_id = string(_rawID)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyIPLocation Parsing the body for of ipLocation
func _requestBodyIPLocation(w http.ResponseWriter, r *http.Request) (_ipLocation *githubComWzshimingJumpwaySettingsConfig.IPLocation, err error) {

	defer r.Body.Close()

	var __ipLocation []byte
	__ipLocation, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__ipLocation, &_ipLocation)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyIP Parsing the body for of ip
func _requestBodyIP(w http.ResponseWriter, r *http.Request) (_ip *githubComWzshimingJumpwaySettingsConfig.IP, err error) {

	defer r.Body.Close()

	var __ip []byte
	__ip, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__ip, &_ip)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyLanguage Parsing the body for of language
func _requestBodyLanguage(w http.ResponseWriter, r *http.Request) (_language *githubComWzshimingJumpwayAppWebServicesConfigs.LanguageSelection, err error) {

	defer r.Body.Close()

	var __language []byte
	__language, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__language, &_language)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestPathMode Parsing the path for of mode
func _requestPathMode(w http.ResponseWriter, r *http.Request) (_mode string, err error) {

	var _rawMode = mux.Vars(r)["mode"]
	_mode = string(_rawMode)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestPathName Parsing the path for of name
func _requestPathName(w http.ResponseWriter, r *http.Request) (_name string, err error) {

	var _rawName = mux.Vars(r)["name"]
	_name = string(_rawName)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyNoProxy Parsing the body for of noProxy
func _requestBodyNoProxy(w http.ResponseWriter, r *http.Request) (_noProxy *githubComWzshimingJumpwaySettingsConfig.NoProxy, err error) {

	defer r.Body.Close()

	var __noProxy []byte
	__noProxy, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__noProxy, &_noProxy)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyNodes Parsing the body for of nodes
func _requestBodyNodes(w http.ResponseWriter, r *http.Request) (_nodes *githubComWzshimingJumpwaySettings.NodesChange, err error) {

	defer r.Body.Close()

	var __nodes []byte
	__nodes, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__nodes, &_nodes)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyQuery Parsing the body for of query
func _requestBodyQuery(w http.ResponseWriter, r *http.Request) (_query *githubComWzshimingJumpwayAppWebServicesGeo.Query, err error) {

	defer r.Body.Close()

	var __query []byte
	__query, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__query, &_query)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyR Parsing the body for of r
func _requestBodyR(w http.ResponseWriter, r *http.Request) (_r *githubComWzshimingJumpwaySettingsConfig.Rule, err error) {

	defer r.Body.Close()

	var __r []byte
	__r, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__r, &_r)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRaw Parsing the body for of raw
func _requestBodyRaw(w http.ResponseWriter, r *http.Request) (_raw *githubComWzshimingJumpwayAppWebServicesConfigs.RawConfig, err error) {

	defer r.Body.Close()

	var __raw []byte
	__raw, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__raw, &_raw)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest Parsing the body for of request
func _requestBodyRequest(w http.ResponseWriter, r *http.Request) (_request *githubComWzshimingJumpwayAppWebServicesConfigs.RouteTraceRequest, err error) {

	defer r.Body.Close()

	var __request []byte
	__request, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request, &_request)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest_1 Parsing the body for of request
func _requestBodyRequest_1(w http.ResponseWriter, r *http.Request) (_request_1 *githubComWzshimingJumpwayAppWebServicesConfigs.CopyCommandsRequest, err error) {

	defer r.Body.Close()

	var __request_1 []byte
	__request_1, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request_1, &_request_1)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest_2 Parsing the body for of request
func _requestBodyRequest_2(w http.ResponseWriter, r *http.Request) (_request_2 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ViaRequest, err error) {

	defer r.Body.Close()

	var __request_2 []byte
	__request_2, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request_2, &_request_2)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest_3 Parsing the body for of request
func _requestBodyRequest_3(w http.ResponseWriter, r *http.Request) (_request_3 *githubComWzshimingJumpwayAppWebServicesDiagnostics.LatencyRequest, err error) {

	defer r.Body.Close()

	var __request_3 []byte
	__request_3, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request_3, &_request_3)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest_4 Parsing the body for of request
func _requestBodyRequest_4(w http.ResponseWriter, r *http.Request) (_request_4 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ExitsRequest, err error) {

	defer r.Body.Close()

	var __request_4 []byte
	__request_4, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request_4, &_request_4)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyRequest_5 Parsing the body for of request
func _requestBodyRequest_5(w http.ResponseWriter, r *http.Request) (_request_5 *githubComWzshimingJumpwayAppWebServicesDiagnostics.BandwidthRequest, err error) {

	defer r.Body.Close()

	var __request_5 []byte
	__request_5, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__request_5, &_request_5)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodySelection Parsing the body for of selection
func _requestBodySelection(w http.ResponseWriter, r *http.Request) (_selection *githubComWzshimingJumpwayAppWebServicesConfigs.ModeSelection, err error) {

	defer r.Body.Close()

	var __selection []byte
	__selection, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__selection, &_selection)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodySetting Parsing the body for of setting
func _requestBodySetting(w http.ResponseWriter, r *http.Request) (_setting *githubComWzshimingJumpwayAppWebServicesAuthorization.Setting, err error) {

	defer r.Body.Close()

	var __setting []byte
	__setting, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__setting, &_setting)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyStartup Parsing the body for of startup
func _requestBodyStartup(w http.ResponseWriter, r *http.Request) (_startup *githubComWzshimingJumpwayAppWebServicesConfigs.StartupSelection, err error) {

	defer r.Body.Close()

	var __startup []byte
	__startup, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__startup, &_startup)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodySwitches Parsing the body for of switches
func _requestBodySwitches(w http.ResponseWriter, r *http.Request) (_switches *map[string]bool, err error) {

	defer r.Body.Close()

	var __switches []byte
	__switches, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__switches, &_switches)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodySystemProxy Parsing the body for of systemProxy
func _requestBodySystemProxy(w http.ResponseWriter, r *http.Request) (_systemProxy *githubComWzshimingJumpwaySettings.SystemProxy, err error) {

	defer r.Body.Close()

	var __systemProxy []byte
	__systemProxy, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__systemProxy, &_systemProxy)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyTproxy Parsing the body for of tproxy
func _requestBodyTproxy(w http.ResponseWriter, r *http.Request) (_tproxy *githubComWzshimingJumpwaySettingsConfig.TPROXY, err error) {

	defer r.Body.Close()

	var __tproxy []byte
	__tproxy, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__tproxy, &_tproxy)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyTun Parsing the body for of tun
func _requestBodyTun(w http.ResponseWriter, r *http.Request) (_tun *githubComWzshimingJumpwaySettingsConfig.TUN, err error) {

	defer r.Body.Close()

	var __tun []byte
	__tun, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__tun, &_tun)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _requestBodyUDP Parsing the body for of udp
func _requestBodyUDP(w http.ResponseWriter, r *http.Request) (_udp *githubComWzshimingJumpwaySettingsConfig.UDP, err error) {

	defer r.Body.Close()

	var __udp []byte
	__udp, err = ioutil.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	err = json.Unmarshal(__udp, &_udp)
	if err != nil {
		http.Error(w, err.Error(), 400)

		return
	}

	return
}

// _operationPutPrivileged Is the route of Update
func _operationPutPrivileged(s *githubComWzshimingJumpwayAppWebServicesAuthorization.PrivilegedService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Update.setting
	var _setting *githubComWzshimingJumpwayAppWebServicesAuthorization.Setting
	// responses github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Update.status
	var _status *githubComWzshimingJumpwayAppWebServicesAuthorization.Status
	// responses github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Update.err
	var _err error

	// Parsing setting.
	_setting, _err = _requestBodySetting(w, r)
	if _err != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Update.
	_status, _err = s.Update(_setting)

	// Response code 200 OK for status.
	if _status != nil {
		var __status []byte
		__status, _err = json.Marshal(_status)
		if _err != nil {
			http.Error(w, _err.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__status)
		return
	}

	// Response code 400 Bad Request for err.
	if _err != nil {
		http.Error(w, _err.Error(), 400)
		return
	}

	var __status []byte
	__status, _err = json.Marshal(_status)
	if _err != nil {
		http.Error(w, _err.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__status)

	return
}

// _operationGetPrivileged Is the route of Get
func _operationGetPrivileged(s *githubComWzshimingJumpwayAppWebServicesAuthorization.PrivilegedService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Get.status
	var _status *githubComWzshimingJumpwayAppWebServicesAuthorization.Status
	// responses github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Get.err
	var _err error

	// Call github.com/wzshiming/jumpway/app/web/services/authorization PrivilegedService.Get.
	_status, _err = s.Get()

	// Response code 200 OK for status.
	if _status != nil {
		var __status []byte
		__status, _err = json.Marshal(_status)
		if _err != nil {
			http.Error(w, _err.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__status)
		return
	}

	// Response code 400 Bad Request for err.
	if _err != nil {
		http.Error(w, _err.Error(), 400)
		return
	}

	var __status []byte
	__status, _err = json.Marshal(_status)
	if _err != nil {
		http.Error(w, _err.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__status)

	return
}

// _operationPutConfigsWebUI Is the route of UpdateWebUI
func _operationPutConfigsWebUI(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateWebUI.address
	var _address *githubComWzshimingJumpwaySettingsConfig.Address
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateWebUI.err
	var _err_1 error

	// Parsing address.
	_address, _err_1 = _requestBodyAddress(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateWebUI.
	_err_1 = s.UpdateWebUI(_address)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsUDP Is the route of UpdateUDP
func _operationPutConfigsUDP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateUDP.udp
	var _udp *githubComWzshimingJumpwaySettingsConfig.UDP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateUDP.err
	var _err_1 error

	// Parsing udp.
	_udp, _err_1 = _requestBodyUDP(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateUDP.
	_err_1 = s.UpdateUDP(_udp)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsTun Is the route of UpdateTUN
func _operationPutConfigsTun(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTUN.tun
	var _tun *githubComWzshimingJumpwaySettingsConfig.TUN
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTUN.err
	var _err_1 error

	// Parsing tun.
	_tun, _err_1 = _requestBodyTun(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTUN.
	_err_1 = s.UpdateTUN(_tun)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsTproxy Is the route of UpdateTPROXY
func _operationPutConfigsTproxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTPROXY.tproxy
	var _tproxy *githubComWzshimingJumpwaySettingsConfig.TPROXY
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTPROXY.err
	var _err_1 error

	// Parsing tproxy.
	_tproxy, _err_1 = _requestBodyTproxy(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateTPROXY.
	_err_1 = s.UpdateTPROXY(_tproxy)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsSystemProxy Is the route of UpdateSystemProxy
func _operationPutConfigsSystemProxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateSystemProxy.systemProxy
	var _systemProxy *githubComWzshimingJumpwaySettings.SystemProxy
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateSystemProxy.err
	var _err_1 error

	// Parsing systemProxy.
	_systemProxy, _err_1 = _requestBodySystemProxy(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateSystemProxy.
	_err_1 = s.UpdateSystemProxy(_systemProxy)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsStartup Is the route of UpdateStartup
func _operationPutConfigsStartup(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateStartup.startup
	var _startup *githubComWzshimingJumpwayAppWebServicesConfigs.StartupSelection
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateStartup.err
	var _err_1 error

	// Parsing startup.
	_startup, _err_1 = _requestBodyStartup(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateStartup.
	_err_1 = s.UpdateStartup(_startup)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsRulesName Is the route of UpdateRule
func _operationPutConfigsRulesName(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRule.name
	var _name string
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRule.r
	var _r *githubComWzshimingJumpwaySettingsConfig.Rule
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRule.err
	var _err_1 error

	// Parsing name.
	_name, _err_1 = _requestPathName(w, r)
	if _err_1 != nil {
		return
	}

	// Parsing r.
	_r, _err_1 = _requestBodyR(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRule.
	_err_1 = s.UpdateRule(_name, _r)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsRaw Is the route of UpdateRaw
func _operationPutConfigsRaw(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRaw.raw
	var _raw *githubComWzshimingJumpwayAppWebServicesConfigs.RawConfig
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRaw.err
	var _err_1 error

	// Parsing raw.
	_raw, _err_1 = _requestBodyRaw(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateRaw.
	_err_1 = s.UpdateRaw(_raw)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsNodes Is the route of UpdateNodes
func _operationPutConfigsNodes(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNodes.nodes
	var _nodes *githubComWzshimingJumpwaySettings.NodesChange
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNodes.err
	var _err_1 error

	// Parsing nodes.
	_nodes, _err_1 = _requestBodyNodes(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNodes.
	_err_1 = s.UpdateNodes(_nodes)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsNoProxy Is the route of UpdateNoProxy
func _operationPutConfigsNoProxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNoProxy.noProxy
	var _noProxy *githubComWzshimingJumpwaySettingsConfig.NoProxy
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNoProxy.err
	var _err_1 error

	// Parsing noProxy.
	_noProxy, _err_1 = _requestBodyNoProxy(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateNoProxy.
	_err_1 = s.UpdateNoProxy(_noProxy)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsModesMode Is the route of UpdateMode
func _operationPutConfigsModesMode(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateMode.mode
	var _mode string
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateMode.selection
	var _selection *githubComWzshimingJumpwayAppWebServicesConfigs.ModeSelection
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateMode.err
	var _err_1 error

	// Parsing mode.
	_mode, _err_1 = _requestPathMode(w, r)
	if _err_1 != nil {
		return
	}

	// Parsing selection.
	_selection, _err_1 = _requestBodySelection(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateMode.
	_err_1 = s.UpdateMode(_mode, _selection)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsLists Is the route of UpdateLists
func _operationPutConfigsLists(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLists.all
	var _all *[]githubComWzshimingJumpwaySettingsConfig.List
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLists.err
	var _err_1 error

	// Parsing all.
	_all, _err_1 = _requestBodyAll(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLists.
	_err_1 = s.UpdateLists(_all)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsLanguage Is the route of UpdateLanguage
func _operationPutConfigsLanguage(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLanguage.language
	var _language *githubComWzshimingJumpwayAppWebServicesConfigs.LanguageSelection
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLanguage.err
	var _err_1 error

	// Parsing language.
	_language, _err_1 = _requestBodyLanguage(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateLanguage.
	_err_1 = s.UpdateLanguage(_language)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsIPLocation Is the route of UpdateIPLocation
func _operationPutConfigsIPLocation(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIPLocation.ipLocation
	var _ipLocation *githubComWzshimingJumpwaySettingsConfig.IPLocation
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIPLocation.err
	var _err_1 error

	// Parsing ipLocation.
	_ipLocation, _err_1 = _requestBodyIPLocation(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIPLocation.
	_err_1 = s.UpdateIPLocation(_ipLocation)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsIP Is the route of UpdateIP
func _operationPutConfigsIP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIP.ip
	var _ip *githubComWzshimingJumpwaySettingsConfig.IP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIP.err
	var _err_1 error

	// Parsing ip.
	_ip, _err_1 = _requestBodyIP(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateIP.
	_err_1 = s.UpdateIP(_ip)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsFakeIP Is the route of UpdateFakeIP
func _operationPutConfigsFakeIP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateFakeIP.fakeIP
	var _fakeIP *githubComWzshimingJumpwaySettingsConfig.FakeIP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateFakeIP.err
	var _err_1 error

	// Parsing fakeIP.
	_fakeIP, _err_1 = _requestBodyFakeIP(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateFakeIP.
	_err_1 = s.UpdateFakeIP(_fakeIP)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsDefaultSettings Is the route of UpdateDefaultSettings
func _operationPutConfigsDefaultSettings(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDefaultSettings.defaults
	var _defaults *githubComWzshimingJumpwaySettingsConfig.Defaults
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDefaultSettings.err
	var _err_1 error

	// Parsing defaults.
	_defaults, _err_1 = _requestBodyDefaults(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDefaultSettings.
	_err_1 = s.UpdateDefaultSettings(_defaults)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsDNS Is the route of UpdateDNS
func _operationPutConfigsDNS(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDNS.dns
	var _dns *githubComWzshimingJumpwaySettings.DNSChange
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDNS.err
	var _err_1 error

	// Parsing dns.
	_dns, _err_1 = _requestBodyDNS(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateDNS.
	_err_1 = s.UpdateDNS(_dns)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsCompatibility Is the route of UpdateCompatibility
func _operationPutConfigsCompatibility(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCompatibility.switches
	var _switches *map[string]bool
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCompatibility.err
	var _err_1 error

	// Parsing switches.
	_switches, _err_1 = _requestBodySwitches(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCompatibility.
	_err_1 = s.UpdateCompatibility(_switches)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsCaptureShare Is the route of UpdateCaptureShare
func _operationPutConfigsCaptureShare(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCaptureShare.assign
	var _assign *githubComWzshimingJumpwayAppCaptureshare.Assign
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCaptureShare.err
	var _err_1 error

	// Parsing assign.
	_assign, _err_1 = _requestBodyAssign(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCaptureShare.
	_err_1 = s.UpdateCaptureShare(_assign)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigsCapture Is the route of UpdateCapture
func _operationPutConfigsCapture(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCapture.capture
	var _capture *githubComWzshimingJumpwaySettingsConfig.Capture
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCapture.err
	var _err_1 error

	// Parsing capture.
	_capture, _err_1 = _requestBodyCapture(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.UpdateCapture.
	_err_1 = s.UpdateCapture(_capture)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPutConfigs Is the route of Update
func _operationPutConfigs(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Update.conf
	var _conf *githubComWzshimingJumpwaySettings.Settings
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Update.err
	var _err_1 error

	// Parsing conf.
	_conf, _err_1 = _requestBodyConf(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Update.
	_err_1 = s.Update(_conf)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPostConfigsRoutesTrace Is the route of TraceRoute
func _operationPostConfigsRoutesTrace(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.TraceRoute.request
	var _request *githubComWzshimingJumpwayAppWebServicesConfigs.RouteTraceRequest
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.TraceRoute.trace
	var _trace *githubComWzshimingJumpwayAppApi.RouteTrace
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.TraceRoute.err
	var _err_1 error

	// Parsing request.
	_request, _err_1 = _requestBodyRequest(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.TraceRoute.
	_trace, _err_1 = s.TraceRoute(_request)

	// Response code 200 OK for trace.
	if _trace != nil {
		var __trace []byte
		__trace, _err_1 = json.Marshal(_trace)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__trace)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __trace []byte
	__trace, _err_1 = json.Marshal(_trace)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__trace)

	return
}

// _operationGetConfigsStatus Is the route of Status
func _operationGetConfigsStatus(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Status.status
	var _status_1 *githubComWzshimingJumpwayAppAppapi.Status
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Status.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Status.
	_status_1, _err_1 = s.Status()

	// Response code 200 OK for status.
	if _status_1 != nil {
		var __status_1 []byte
		__status_1, _err_1 = json.Marshal(_status_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__status_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __status_1 []byte
	__status_1, _err_1 = json.Marshal(_status_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__status_1)

	return
}

// _operationPostConfigsListsNameRefresh Is the route of RefreshList
func _operationPostConfigsListsNameRefresh(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshList.name
	var _name string
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshList.err
	var _err_1 error

	// Parsing name.
	_name, _err_1 = _requestPathName(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshList.
	_err_1 = s.RefreshList(_name)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPostConfigsDNSNameHostsFilesRefresh Is the route of RefreshHostsFiles
func _operationPostConfigsDNSNameHostsFilesRefresh(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshHostsFiles.name
	var _name string
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshHostsFiles.err
	var _err_1 error

	// Parsing name.
	_name, _err_1 = _requestPathName(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.RefreshHostsFiles.
	_err_1 = s.RefreshHostsFiles(_name)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPostConfigsCaptureSharePreview Is the route of PreviewCaptureShare
func _operationPostConfigsCaptureSharePreview(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.PreviewCaptureShare.assign
	var _assign *githubComWzshimingJumpwayAppCaptureshare.Assign
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.PreviewCaptureShare.share
	var _share *githubComWzshimingJumpwayAppWebServicesConfigs.CaptureShare
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.PreviewCaptureShare.err
	var _err_1 error

	// Parsing assign.
	_assign, _err_1 = _requestBodyAssign(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.PreviewCaptureShare.
	_share, _err_1 = s.PreviewCaptureShare(_assign)

	// Response code 200 OK for share.
	if _share != nil {
		var __share []byte
		__share, _err_1 = json.Marshal(_share)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__share)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __share []byte
	__share, _err_1 = json.Marshal(_share)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__share)

	return
}

// _operationGetConfigsRules Is the route of ListRules
func _operationGetConfigsRules(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListRules.rules
	var _rules []githubComWzshimingJumpwaySettingsConfig.Rule
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListRules.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListRules.
	_rules, _err_1 = s.ListRules()

	// Response code 200 OK for rules.
	if _rules != nil {
		var __rules []byte
		__rules, _err_1 = json.Marshal(_rules)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__rules)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __rules []byte
	__rules, _err_1 = json.Marshal(_rules)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__rules)

	return
}

// _operationGetConfigsLists Is the route of ListLists
func _operationGetConfigsLists(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListLists.all
	var _all_1 []githubComWzshimingJumpwaySettingsConfig.List
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListLists.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListLists.
	_all_1, _err_1 = s.ListLists()

	// Response code 200 OK for all.
	if _all_1 != nil {
		var __all_1 []byte
		__all_1, _err_1 = json.Marshal(_all_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__all_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __all_1 []byte
	__all_1, _err_1 = json.Marshal(_all_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__all_1)

	return
}

// _operationGetConfigsListsStatus Is the route of ListListStatus
func _operationGetConfigsListsStatus(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListListStatus.statuses
	var _statuses []githubComWzshimingBoredClient.List
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListListStatus.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListListStatus.
	_statuses, _err_1 = s.ListListStatus()

	// Response code 200 OK for statuses.
	if _statuses != nil {
		var __statuses []byte
		__statuses, _err_1 = json.Marshal(_statuses)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__statuses)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __statuses []byte
	__statuses, _err_1 = json.Marshal(_statuses)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__statuses)

	return
}

// _operationGetConfigsDNSHostsFilesStatus Is the route of ListHostsFileStatus
func _operationGetConfigsDNSHostsFilesStatus(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListHostsFileStatus.statuses
	var _statuses []githubComWzshimingBoredClient.List
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListHostsFileStatus.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListHostsFileStatus.
	_statuses, _err_1 = s.ListHostsFileStatus()

	// Response code 200 OK for statuses.
	if _statuses != nil {
		var __statuses []byte
		__statuses, _err_1 = json.Marshal(_statuses)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__statuses)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __statuses []byte
	__statuses, _err_1 = json.Marshal(_statuses)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__statuses)

	return
}

// _operationGetConfigsCompatibility Is the route of ListCompatibility
func _operationGetConfigsCompatibility(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListCompatibility.options
	var _options []githubComWzshimingJumpwayAppWebServicesConfigs.CompatibilityOption
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListCompatibility.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ListCompatibility.
	_options, _err_1 = s.ListCompatibility()

	// Response code 200 OK for options.
	if _options != nil {
		var __options []byte
		__options, _err_1 = json.Marshal(_options)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__options)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __options []byte
	__options, _err_1 = json.Marshal(_options)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__options)

	return
}

// _operationGetConfigsWebUI Is the route of GetWebUI
func _operationGetConfigsWebUI(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetWebUI.address
	var _address_1 *githubComWzshimingJumpwaySettingsConfig.Address
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetWebUI.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetWebUI.
	_address_1, _err_1 = s.GetWebUI()

	// Response code 200 OK for address.
	if _address_1 != nil {
		var __address_1 []byte
		__address_1, _err_1 = json.Marshal(_address_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__address_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __address_1 []byte
	__address_1, _err_1 = json.Marshal(_address_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__address_1)

	return
}

// _operationGetConfigsUDP Is the route of GetUDP
func _operationGetConfigsUDP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetUDP.udp
	var _udp_1 *githubComWzshimingJumpwaySettingsConfig.UDP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetUDP.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetUDP.
	_udp_1, _err_1 = s.GetUDP()

	// Response code 200 OK for udp.
	if _udp_1 != nil {
		var __udp_1 []byte
		__udp_1, _err_1 = json.Marshal(_udp_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__udp_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __udp_1 []byte
	__udp_1, _err_1 = json.Marshal(_udp_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__udp_1)

	return
}

// _operationGetConfigsTun Is the route of GetTUN
func _operationGetConfigsTun(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTUN.tun
	var _tun_1 *githubComWzshimingJumpwaySettingsConfig.TUN
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTUN.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTUN.
	_tun_1, _err_1 = s.GetTUN()

	// Response code 200 OK for tun.
	if _tun_1 != nil {
		var __tun_1 []byte
		__tun_1, _err_1 = json.Marshal(_tun_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__tun_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __tun_1 []byte
	__tun_1, _err_1 = json.Marshal(_tun_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__tun_1)

	return
}

// _operationGetConfigsTproxy Is the route of GetTPROXY
func _operationGetConfigsTproxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTPROXY.tproxy
	var _tproxy_1 *githubComWzshimingJumpwaySettingsConfig.TPROXY
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTPROXY.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetTPROXY.
	_tproxy_1, _err_1 = s.GetTPROXY()

	// Response code 200 OK for tproxy.
	if _tproxy_1 != nil {
		var __tproxy_1 []byte
		__tproxy_1, _err_1 = json.Marshal(_tproxy_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__tproxy_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __tproxy_1 []byte
	__tproxy_1, _err_1 = json.Marshal(_tproxy_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__tproxy_1)

	return
}

// _operationGetConfigsSystemProxy Is the route of GetSystemProxy
func _operationGetConfigsSystemProxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemProxy.systemProxy
	var _systemProxy_1 *githubComWzshimingJumpwaySettings.SystemProxy
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemProxy.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemProxy.
	_systemProxy_1, _err_1 = s.GetSystemProxy()

	// Response code 200 OK for systemProxy.
	if _systemProxy_1 != nil {
		var __systemProxy_1 []byte
		__systemProxy_1, _err_1 = json.Marshal(_systemProxy_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__systemProxy_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __systemProxy_1 []byte
	__systemProxy_1, _err_1 = json.Marshal(_systemProxy_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__systemProxy_1)

	return
}

// _operationGetConfigsSystemHosts Is the route of GetSystemHosts
func _operationGetConfigsSystemHosts(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemHosts.systemHosts
	var _systemHosts *githubComWzshimingJumpwayAppWebServicesConfigs.SystemHosts
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemHosts.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetSystemHosts.
	_systemHosts, _err_1 = s.GetSystemHosts()

	// Response code 200 OK for systemHosts.
	if _systemHosts != nil {
		var __systemHosts []byte
		__systemHosts, _err_1 = json.Marshal(_systemHosts)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__systemHosts)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __systemHosts []byte
	__systemHosts, _err_1 = json.Marshal(_systemHosts)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__systemHosts)

	return
}

// _operationGetConfigsRulesName Is the route of GetRule
func _operationGetConfigsRulesName(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRule.name
	var _name string
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRule.rule
	var _rule *githubComWzshimingJumpwaySettingsConfig.Rule
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRule.err
	var _err_1 error

	// Parsing name.
	_name, _err_1 = _requestPathName(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRule.
	_rule, _err_1 = s.GetRule(_name)

	// Response code 200 OK for rule.
	if _rule != nil {
		var __rule []byte
		__rule, _err_1 = json.Marshal(_rule)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__rule)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __rule []byte
	__rule, _err_1 = json.Marshal(_rule)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__rule)

	return
}

// _operationGetConfigsRouting Is the route of GetRouting
func _operationGetConfigsRouting(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRouting.routing
	var _routing *githubComWzshimingJumpwayAppWebServicesConfigs.Routing
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRouting.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRouting.
	_routing, _err_1 = s.GetRouting()

	// Response code 200 OK for routing.
	if _routing != nil {
		var __routing []byte
		__routing, _err_1 = json.Marshal(_routing)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__routing)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __routing []byte
	__routing, _err_1 = json.Marshal(_routing)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__routing)

	return
}

// _operationGetConfigsRaw Is the route of GetRaw
func _operationGetConfigsRaw(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRaw.raw
	var _raw_1 *githubComWzshimingJumpwayAppWebServicesConfigs.RawConfig
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRaw.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetRaw.
	_raw_1, _err_1 = s.GetRaw()

	// Response code 200 OK for raw.
	if _raw_1 != nil {
		var __raw_1 []byte
		__raw_1, _err_1 = json.Marshal(_raw_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__raw_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __raw_1 []byte
	__raw_1, _err_1 = json.Marshal(_raw_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__raw_1)

	return
}

// _operationGetConfigsNodes Is the route of GetNodes
func _operationGetConfigsNodes(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNodes.nodes
	var _nodes_1 *githubComWzshimingJumpwayAppWebServicesConfigs.Nodes
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNodes.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNodes.
	_nodes_1, _err_1 = s.GetNodes()

	// Response code 200 OK for nodes.
	if _nodes_1 != nil {
		var __nodes_1 []byte
		__nodes_1, _err_1 = json.Marshal(_nodes_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__nodes_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __nodes_1 []byte
	__nodes_1, _err_1 = json.Marshal(_nodes_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__nodes_1)

	return
}

// _operationGetConfigsNoProxy Is the route of GetNoProxy
func _operationGetConfigsNoProxy(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNoProxy.noProxy
	var _noProxy_1 *githubComWzshimingJumpwaySettingsConfig.NoProxy
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNoProxy.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetNoProxy.
	_noProxy_1, _err_1 = s.GetNoProxy()

	// Response code 200 OK for noProxy.
	if _noProxy_1 != nil {
		var __noProxy_1 []byte
		__noProxy_1, _err_1 = json.Marshal(_noProxy_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__noProxy_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __noProxy_1 []byte
	__noProxy_1, _err_1 = json.Marshal(_noProxy_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__noProxy_1)

	return
}

// _operationGetConfigsIPLocation Is the route of GetIPLocation
func _operationGetConfigsIPLocation(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIPLocation.ipLocation
	var _ipLocation_1 *githubComWzshimingJumpwaySettingsConfig.IPLocation
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIPLocation.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIPLocation.
	_ipLocation_1, _err_1 = s.GetIPLocation()

	// Response code 200 OK for ipLocation.
	if _ipLocation_1 != nil {
		var __ipLocation_1 []byte
		__ipLocation_1, _err_1 = json.Marshal(_ipLocation_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__ipLocation_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __ipLocation_1 []byte
	__ipLocation_1, _err_1 = json.Marshal(_ipLocation_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__ipLocation_1)

	return
}

// _operationGetConfigsIP Is the route of GetIP
func _operationGetConfigsIP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIP.ip
	var _ip_1 *githubComWzshimingJumpwaySettingsConfig.IP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIP.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetIP.
	_ip_1, _err_1 = s.GetIP()

	// Response code 200 OK for ip.
	if _ip_1 != nil {
		var __ip_1 []byte
		__ip_1, _err_1 = json.Marshal(_ip_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__ip_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __ip_1 []byte
	__ip_1, _err_1 = json.Marshal(_ip_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__ip_1)

	return
}

// _operationGetConfigsFakeIP Is the route of GetFakeIP
func _operationGetConfigsFakeIP(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetFakeIP.fakeIP
	var _fakeIP_1 *githubComWzshimingJumpwaySettingsConfig.FakeIP
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetFakeIP.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetFakeIP.
	_fakeIP_1, _err_1 = s.GetFakeIP()

	// Response code 200 OK for fakeIP.
	if _fakeIP_1 != nil {
		var __fakeIP_1 []byte
		__fakeIP_1, _err_1 = json.Marshal(_fakeIP_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__fakeIP_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __fakeIP_1 []byte
	__fakeIP_1, _err_1 = json.Marshal(_fakeIP_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__fakeIP_1)

	return
}

// _operationGetConfigsDefaults Is the route of GetDefaults
func _operationGetConfigsDefaults(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaults.defaults
	var _defaults_1 *githubComWzshimingJumpwayAppApi.Defaults
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaults.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaults.
	_defaults_1, _err_1 = s.GetDefaults()

	// Response code 200 OK for defaults.
	if _defaults_1 != nil {
		var __defaults_1 []byte
		__defaults_1, _err_1 = json.Marshal(_defaults_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__defaults_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __defaults_1 []byte
	__defaults_1, _err_1 = json.Marshal(_defaults_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__defaults_1)

	return
}

// _operationGetConfigsDefaultSettings Is the route of GetDefaultSettings
func _operationGetConfigsDefaultSettings(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaultSettings.defaults
	var _defaults_2 *githubComWzshimingJumpwaySettingsConfig.Defaults
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaultSettings.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDefaultSettings.
	_defaults_2, _err_1 = s.GetDefaultSettings()

	// Response code 200 OK for defaults.
	if _defaults_2 != nil {
		var __defaults_2 []byte
		__defaults_2, _err_1 = json.Marshal(_defaults_2)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__defaults_2)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __defaults_2 []byte
	__defaults_2, _err_1 = json.Marshal(_defaults_2)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__defaults_2)

	return
}

// _operationGetConfigsDNS Is the route of GetDNS
func _operationGetConfigsDNS(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDNS.dns
	var _dns_1 *githubComWzshimingJumpwaySettingsConfig.DNS
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDNS.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetDNS.
	_dns_1, _err_1 = s.GetDNS()

	// Response code 200 OK for dns.
	if _dns_1 != nil {
		var __dns_1 []byte
		__dns_1, _err_1 = json.Marshal(_dns_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__dns_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __dns_1 []byte
	__dns_1, _err_1 = json.Marshal(_dns_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__dns_1)

	return
}

// _operationGetConfigsCaptureShare Is the route of GetCaptureShare
func _operationGetConfigsCaptureShare(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCaptureShare.share
	var _share *githubComWzshimingJumpwayAppWebServicesConfigs.CaptureShare
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCaptureShare.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCaptureShare.
	_share, _err_1 = s.GetCaptureShare()

	// Response code 200 OK for share.
	if _share != nil {
		var __share []byte
		__share, _err_1 = json.Marshal(_share)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__share)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __share []byte
	__share, _err_1 = json.Marshal(_share)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__share)

	return
}

// _operationGetConfigsCapture Is the route of GetCapture
func _operationGetConfigsCapture(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCapture.capture
	var _capture_1 *githubComWzshimingJumpwaySettingsConfig.Capture
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCapture.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.GetCapture.
	_capture_1, _err_1 = s.GetCapture()

	// Response code 200 OK for capture.
	if _capture_1 != nil {
		var __capture_1 []byte
		__capture_1, _err_1 = json.Marshal(_capture_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__capture_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __capture_1 []byte
	__capture_1, _err_1 = json.Marshal(_capture_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__capture_1)

	return
}

// _operationGetConfigs Is the route of Get
func _operationGetConfigs(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Get.conf
	var _conf_1 *githubComWzshimingJumpwaySettings.Settings
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Get.err
	var _err_1 error

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.Get.
	_conf_1, _err_1 = s.Get()

	// Response code 200 OK for conf.
	if _conf_1 != nil {
		var __conf_1 []byte
		__conf_1, _err_1 = json.Marshal(_conf_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__conf_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __conf_1 []byte
	__conf_1, _err_1 = json.Marshal(_conf_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__conf_1)

	return
}

// _operationPostConfigsTunExplain Is the route of ExplainTUN
func _operationPostConfigsTunExplain(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTUN.tun
	var _tun *githubComWzshimingJumpwaySettingsConfig.TUN
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTUN.explanation
	var _explanation *githubComWzshimingJumpwayAppApi.TUNExplanation
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTUN.err
	var _err_1 error

	// Parsing tun.
	_tun, _err_1 = _requestBodyTun(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTUN.
	_explanation, _err_1 = s.ExplainTUN(_tun)

	// Response code 200 OK for explanation.
	if _explanation != nil {
		var __explanation []byte
		__explanation, _err_1 = json.Marshal(_explanation)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__explanation)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __explanation []byte
	__explanation, _err_1 = json.Marshal(_explanation)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__explanation)

	return
}

// _operationPostConfigsTproxyExplain Is the route of ExplainTPROXY
func _operationPostConfigsTproxyExplain(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTPROXY.tproxy
	var _tproxy *githubComWzshimingJumpwaySettingsConfig.TPROXY
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTPROXY.explanation
	var _explanation_1 *githubComWzshimingJumpwayAppApi.TPROXYExplanation
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTPROXY.err
	var _err_1 error

	// Parsing tproxy.
	_tproxy, _err_1 = _requestBodyTproxy(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.ExplainTPROXY.
	_explanation_1, _err_1 = s.ExplainTPROXY(_tproxy)

	// Response code 200 OK for explanation.
	if _explanation_1 != nil {
		var __explanation_1 []byte
		__explanation_1, _err_1 = json.Marshal(_explanation_1)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__explanation_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __explanation_1 []byte
	__explanation_1, _err_1 = json.Marshal(_explanation_1)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__explanation_1)

	return
}

// _operationDeleteConfigsRulesName Is the route of DeleteRule
func _operationDeleteConfigsRulesName(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.DeleteRule.name
	var _name string
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.DeleteRule.err
	var _err_1 error

	// Parsing name.
	_name, _err_1 = _requestPathName(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.DeleteRule.
	_err_1 = s.DeleteRule(_name)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPostConfigsRules Is the route of CreateRule
func _operationPostConfigsRules(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CreateRule.r
	var _r *githubComWzshimingJumpwaySettingsConfig.Rule
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CreateRule.err
	var _err_1 error

	// Parsing r.
	_r, _err_1 = _requestBodyR(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CreateRule.
	_err_1 = s.CreateRule(_r)

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationPostConfigsSystemProxyCopyCommands Is the route of CopyCommands
func _operationPostConfigsSystemProxyCopyCommands(s *githubComWzshimingJumpwayAppWebServicesConfigs.ConfigsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CopyCommands.request
	var _request_1 *githubComWzshimingJumpwayAppWebServicesConfigs.CopyCommandsRequest
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CopyCommands.commands
	var _commands *githubComWzshimingJumpwayAppAppapi.CopyCommands
	// responses github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CopyCommands.err
	var _err_1 error

	// Parsing request.
	_request_1, _err_1 = _requestBodyRequest_1(w, r)
	if _err_1 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/configs ConfigsService.CopyCommands.
	_commands, _err_1 = s.CopyCommands(_request_1)

	// Response code 200 OK for commands.
	if _commands != nil {
		var __commands []byte
		__commands, _err_1 = json.Marshal(_commands)
		if _err_1 != nil {
			http.Error(w, _err_1.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__commands)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 400)
		return
	}

	var __commands []byte
	__commands, _err_1 = json.Marshal(_commands)
	if _err_1 != nil {
		http.Error(w, _err_1.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__commands)

	return
}

// _operationPostDiagnosticsUDP Is the route of TestUDP
func _operationPostDiagnosticsUDP(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestUDP.request
	var _request_2 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ViaRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestUDP.test
	var _test *githubComWzshimingJumpwayAppWebServicesDiagnostics.UDPTest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestUDP.err
	var _err_2 error

	// Parsing request.
	_request_2, _err_2 = _requestBodyRequest_2(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestUDP.
	_test, _err_2 = s.TestUDP(r.Context(), _request_2)

	// Response code 200 OK for test.
	if _test != nil {
		var __test []byte
		__test, _err_2 = json.Marshal(_test)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__test)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __test []byte
	__test, _err_2 = json.Marshal(_test)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__test)

	return
}

// _operationPostDiagnosticsLatency Is the route of TestLatency
func _operationPostDiagnosticsLatency(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestLatency.request
	var _request_3 *githubComWzshimingJumpwayAppWebServicesDiagnostics.LatencyRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestLatency.latency
	var _latency *githubComWzshimingJumpwayAppWebServicesDiagnostics.Latency
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestLatency.err
	var _err_2 error

	// Parsing request.
	_request_3, _err_2 = _requestBodyRequest_3(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestLatency.
	_latency, _err_2 = s.TestLatency(r.Context(), _request_3)

	// Response code 200 OK for latency.
	if _latency != nil {
		var __latency []byte
		__latency, _err_2 = json.Marshal(_latency)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__latency)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __latency []byte
	__latency, _err_2 = json.Marshal(_latency)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__latency)

	return
}

// _operationPostDiagnosticsIpv6 Is the route of TestIPv6
func _operationPostDiagnosticsIpv6(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestIPv6.request
	var _request_2 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ViaRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestIPv6.ipv6
	var _ipv6 *githubComWzshimingJumpwayAppWebServicesDiagnostics.IPv6
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestIPv6.err
	var _err_2 error

	// Parsing request.
	_request_2, _err_2 = _requestBodyRequest_2(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestIPv6.
	_ipv6, _err_2 = s.TestIPv6(r.Context(), _request_2)

	// Response code 200 OK for ipv6.
	if _ipv6 != nil {
		var __ipv6 []byte
		__ipv6, _err_2 = json.Marshal(_ipv6)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__ipv6)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __ipv6 []byte
	__ipv6, _err_2 = json.Marshal(_ipv6)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__ipv6)

	return
}

// _operationPostDiagnosticsExits Is the route of TestExits
func _operationPostDiagnosticsExits(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExits.request
	var _request_4 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ExitsRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExits.exits
	var _exits *githubComWzshimingJumpwayAppWebServicesDiagnostics.Exits
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExits.err
	var _err_2 error

	// Parsing request.
	_request_4, _err_2 = _requestBodyRequest_4(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExits.
	_exits, _err_2 = s.TestExits(r.Context(), _request_4)

	// Response code 200 OK for exits.
	if _exits != nil {
		var __exits []byte
		__exits, _err_2 = json.Marshal(_exits)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__exits)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __exits []byte
	__exits, _err_2 = json.Marshal(_exits)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__exits)

	return
}

// _operationPostDiagnosticsIP Is the route of TestExitIP
func _operationPostDiagnosticsIP(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExitIP.request
	var _request_2 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ViaRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExitIP.exit
	var _exit *githubComWzshimingJumpwayAppWebServicesDiagnostics.ExitIP
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExitIP.err
	var _err_2 error

	// Parsing request.
	_request_2, _err_2 = _requestBodyRequest_2(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestExitIP.
	_exit, _err_2 = s.TestExitIP(r.Context(), _request_2)

	// Response code 200 OK for exit.
	if _exit != nil {
		var __exit []byte
		__exit, _err_2 = json.Marshal(_exit)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__exit)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __exit []byte
	__exit, _err_2 = json.Marshal(_exit)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__exit)

	return
}

// _operationPostDiagnosticsDNS Is the route of TestDNSLeak
func _operationPostDiagnosticsDNS(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestDNSLeak.request
	var _request_2 *githubComWzshimingJumpwayAppWebServicesDiagnostics.ViaRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestDNSLeak.leak
	var _leak *githubComWzshimingJumpwayAppWebServicesDiagnostics.DNSLeak
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestDNSLeak.err
	var _err_2 error

	// Parsing request.
	_request_2, _err_2 = _requestBodyRequest_2(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestDNSLeak.
	_leak, _err_2 = s.TestDNSLeak(r.Context(), _request_2)

	// Response code 200 OK for leak.
	if _leak != nil {
		var __leak []byte
		__leak, _err_2 = json.Marshal(_leak)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__leak)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __leak []byte
	__leak, _err_2 = json.Marshal(_leak)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__leak)

	return
}

// _operationPostDiagnosticsBandwidth Is the route of TestBandwidth
func _operationPostDiagnosticsBandwidth(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestBandwidth.request
	var _request_5 *githubComWzshimingJumpwayAppWebServicesDiagnostics.BandwidthRequest
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestBandwidth.bandwidth
	var _bandwidth *githubComWzshimingJumpwayAppWebServicesDiagnostics.Bandwidth
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestBandwidth.err
	var _err_2 error

	// Parsing request.
	_request_5, _err_2 = _requestBodyRequest_5(w, r)
	if _err_2 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.TestBandwidth.
	_bandwidth, _err_2 = s.TestBandwidth(r.Context(), _request_5)

	// Response code 200 OK for bandwidth.
	if _bandwidth != nil {
		var __bandwidth []byte
		__bandwidth, _err_2 = json.Marshal(_bandwidth)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__bandwidth)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __bandwidth []byte
	__bandwidth, _err_2 = json.Marshal(_bandwidth)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__bandwidth)

	return
}

// _operationGetDiagnosticsVias Is the route of ListVias
func _operationGetDiagnosticsVias(s *githubComWzshimingJumpwayAppWebServicesDiagnostics.DiagnosticsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.ListVias.vias
	var _vias *githubComWzshimingJumpwayAppApi.ProbeVias
	// responses github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.ListVias.err
	var _err_2 error

	// Call github.com/wzshiming/jumpway/app/web/services/diagnostics DiagnosticsService.ListVias.
	_vias, _err_2 = s.ListVias()

	// Response code 200 OK for vias.
	if _vias != nil {
		var __vias []byte
		__vias, _err_2 = json.Marshal(_vias)
		if _err_2 != nil {
			http.Error(w, _err_2.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__vias)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 400)
		return
	}

	var __vias []byte
	__vias, _err_2 = json.Marshal(_vias)
	if _err_2 != nil {
		http.Error(w, _err_2.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__vias)

	return
}

// _operationGetGeoStatus Is the route of Status
func _operationGetGeoStatus(s *githubComWzshimingJumpwayAppWebServicesGeo.GeoService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.Status.status
	var _status_2 *githubComWzshimingBoredClient.GeoIP
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.Status.err
	var _err_3 error

	// Call github.com/wzshiming/jumpway/app/web/services/geo GeoService.Status.
	_status_2, _err_3 = s.Status()

	// Response code 200 OK for status.
	if _status_2 != nil {
		var __status_2 []byte
		__status_2, _err_3 = json.Marshal(_status_2)
		if _err_3 != nil {
			http.Error(w, _err_3.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__status_2)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 400)
		return
	}

	var __status_2 []byte
	__status_2, _err_3 = json.Marshal(_status_2)
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__status_2)

	return
}

// _operationPostGeo Is the route of Lookup
func _operationPostGeo(s *githubComWzshimingJumpwayAppWebServicesGeo.GeoService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/geo GeoService.Lookup.query
	var _query *githubComWzshimingJumpwayAppWebServicesGeo.Query
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.Lookup.result
	var _result *githubComWzshimingJumpwayAppWebServicesGeo.Result
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.Lookup.err
	var _err_3 error

	// Parsing query.
	_query, _err_3 = _requestBodyQuery(w, r)
	if _err_3 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/geo GeoService.Lookup.
	_result, _err_3 = s.Lookup(_query)

	// Response code 200 OK for result.
	if _result != nil {
		var __result []byte
		__result, _err_3 = json.Marshal(_result)
		if _err_3 != nil {
			http.Error(w, _err_3.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__result)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 400)
		return
	}

	var __result []byte
	__result, _err_3 = json.Marshal(_result)
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__result)

	return
}

// _operationGetGeoSources Is the route of ListSources
func _operationGetGeoSources(s *githubComWzshimingJumpwayAppWebServicesGeo.GeoService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.ListSources.sources
	var _sources *githubComWzshimingJumpwayAppWebServicesGeo.Sources
	// responses github.com/wzshiming/jumpway/app/web/services/geo GeoService.ListSources.err
	var _err_3 error

	// Call github.com/wzshiming/jumpway/app/web/services/geo GeoService.ListSources.
	_sources, _err_3 = s.ListSources()

	// Response code 200 OK for sources.
	if _sources != nil {
		var __sources []byte
		__sources, _err_3 = json.Marshal(_sources)
		if _err_3 != nil {
			http.Error(w, _err_3.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__sources)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 400)
		return
	}

	var __sources []byte
	__sources, _err_3 = json.Marshal(_sources)
	if _err_3 != nil {
		http.Error(w, _err_3.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__sources)

	return
}

// _operationGetProcessesTargets Is the route of GetTargets
func _operationGetProcessesTargets(s *githubComWzshimingJumpwayAppWebServicesProcesses.ProcessesService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.GetTargets.report
	var _report *githubComWzshimingJumpwayAppWebServicesProcesses.ObservedReport
	// responses github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.GetTargets.err
	var _err_4 error

	// Call github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.GetTargets.
	_report, _err_4 = s.GetTargets()

	// Response code 200 OK for report.
	if _report != nil {
		var __report []byte
		__report, _err_4 = json.Marshal(_report)
		if _err_4 != nil {
			http.Error(w, _err_4.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__report)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_4 != nil {
		http.Error(w, _err_4.Error(), 400)
		return
	}

	var __report []byte
	__report, _err_4 = json.Marshal(_report)
	if _err_4 != nil {
		http.Error(w, _err_4.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__report)

	return
}

// _operationGetProcesses Is the route of Get
func _operationGetProcesses(s *githubComWzshimingJumpwayAppWebServicesProcesses.ProcessesService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.Get.report
	var _report_1 *githubComWzshimingJumpwayAppWebServicesProcesses.Report
	// responses github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.Get.err
	var _err_4 error

	// Call github.com/wzshiming/jumpway/app/web/services/processes ProcessesService.Get.
	_report_1, _err_4 = s.Get()

	// Response code 200 OK for report.
	if _report_1 != nil {
		var __report_1 []byte
		__report_1, _err_4 = json.Marshal(_report_1)
		if _err_4 != nil {
			http.Error(w, _err_4.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__report_1)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_4 != nil {
		http.Error(w, _err_4.Error(), 400)
		return
	}

	var __report_1 []byte
	__report_1, _err_4 = json.Marshal(_report_1)
	if _err_4 != nil {
		http.Error(w, _err_4.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__report_1)

	return
}

// _operationDeleteStats Is the route of Reset
func _operationDeleteStats(s *githubComWzshimingJumpwayAppWebServicesStats.StatsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.Reset.err
	var _err_5 error

	// Call github.com/wzshiming/jumpway/app/web/services/stats StatsService.Reset.
	_err_5 = s.Reset()

	// Response code 400 Bad Request for err.
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}

// _operationGetStatsSummary Is the route of GetSummary
func _operationGetStatsSummary(s *githubComWzshimingJumpwayAppWebServicesStats.StatsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.GetSummary.summary
	var _summary *githubComWzshimingJumpwayAppTraffic.Summary
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.GetSummary.err
	var _err_5 error

	// Call github.com/wzshiming/jumpway/app/web/services/stats StatsService.GetSummary.
	_summary, _err_5 = s.GetSummary()

	// Response code 200 OK for summary.
	if _summary != nil {
		var __summary []byte
		__summary, _err_5 = json.Marshal(_summary)
		if _err_5 != nil {
			http.Error(w, _err_5.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__summary)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 400)
		return
	}

	var __summary []byte
	__summary, _err_5 = json.Marshal(_summary)
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__summary)

	return
}

// _operationGetStats Is the route of Get
func _operationGetStats(s *githubComWzshimingJumpwayAppWebServicesStats.StatsService, w http.ResponseWriter, r *http.Request) {
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.Get.snapshot
	var _snapshot *githubComWzshimingJumpwayAppTraffic.Snapshot
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.Get.err
	var _err_5 error

	// Call github.com/wzshiming/jumpway/app/web/services/stats StatsService.Get.
	_snapshot, _err_5 = s.Get()

	// Response code 200 OK for snapshot.
	if _snapshot != nil {
		var __snapshot []byte
		__snapshot, _err_5 = json.Marshal(_snapshot)
		if _err_5 != nil {
			http.Error(w, _err_5.Error(), 500)

			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(200)
		w.Write(__snapshot)
		return
	}

	// Response code 400 Bad Request for err.
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 400)
		return
	}

	var __snapshot []byte
	__snapshot, _err_5 = json.Marshal(_snapshot)
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 500)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(__snapshot)

	return
}

// _operationDeleteStatsConnectionsID Is the route of Disconnect
func _operationDeleteStatsConnectionsID(s *githubComWzshimingJumpwayAppWebServicesStats.StatsService, w http.ResponseWriter, r *http.Request) {
	// requests github.com/wzshiming/jumpway/app/web/services/stats StatsService.Disconnect.id
	var _id string
	// responses github.com/wzshiming/jumpway/app/web/services/stats StatsService.Disconnect.err
	var _err_5 error

	// Parsing id.
	_id, _err_5 = _requestPathID(w, r)
	if _err_5 != nil {
		return
	}

	// Call github.com/wzshiming/jumpway/app/web/services/stats StatsService.Disconnect.
	_err_5 = s.Disconnect(_id)

	// Response code 400 Bad Request for err.
	if _err_5 != nil {
		http.Error(w, _err_5.Error(), 400)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write([]byte("null"))

	return
}
