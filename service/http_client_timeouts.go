package service

import (
	"net/http"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// Only these two settings affect HTTP connection pools. Every shard of a
// client must use the same snapshot, even during a concurrent settings update.
type relayHTTPTimeouts struct {
	total          time.Duration
	responseHeader time.Duration
}

func currentRelayHTTPTimeouts() relayHTTPTimeouts {
	s := operation_setting.GetRelayTimeoutSetting()
	return relayHTTPTimeouts{
		total:          time.Duration(s.TotalSeconds) * time.Second,
		responseHeader: time.Duration(s.ResponseHeaderSeconds) * time.Second,
	}
}

var (
	relayClientsMu sync.RWMutex
	proxyClients   = &proxyHTTPClientCache{
		clients: make(map[string]*http.Client),
		aliases: make(map[string]string),
	}
)

// Keep a reference to one generation for the whole lookup. A concurrent
// constructor can then only add a stale client to the retired cache.
func currentHTTPClients() (direct, protected *http.Client, cache *proxyHTTPClientCache) {
	relayClientsMu.RLock()
	if proxyClients.timeouts == currentRelayHTTPTimeouts() {
		defer relayClientsMu.RUnlock()
		return httpClient, ssrfProtectedHTTPClient, proxyClients
	}
	relayClientsMu.RUnlock()
	return refreshHTTPClients(false)
}

func refreshHTTPClients(initialize bool) (direct, protected *http.Client, cache *proxyHTTPClientCache) {
	relayClientsMu.Lock()
	timeouts := currentRelayHTTPTimeouts()
	if !initialize && proxyClients.timeouts == timeouts {
		defer relayClientsMu.Unlock()
		return httpClient, ssrfProtectedHTTPClient, proxyClients
	}

	oldCache, oldProtected := proxyClients, ssrfProtectedHTTPClient
	cache = &proxyHTTPClientCache{
		timeouts: timeouts,
		clients:  make(map[string]*http.Client),
		aliases:  make(map[string]string),
	}
	// Preserve the pre-InitHttpClient fallback for callers during startup.
	if initialize || httpClient != nil {
		policy := defaultHTTPTransportPolicy()
		direct = timeouts.newDirectHTTPClient(policy, nil)
		cache.clients[clientCacheKey("", policy)] = direct
		protected = oldProtected
		if initialize || oldCache.timeouts.total != timeouts.total {
			protected = timeouts.newProtectedFetchHTTPClientWithProxy(nil, nil, nil, http.ProxyFromEnvironment)
		}
	}
	httpClient, ssrfProtectedHTTPClient, proxyClients = direct, protected, cache
	relayClientsMu.Unlock()

	// Retire idle sockets only. Active requests keep their original client,
	// transport and deadlines, including requests still reading a stream.
	for _, client := range oldCache.reset() {
		client.CloseIdleConnections()
	}
	if oldProtected != nil && oldProtected != protected {
		oldProtected.CloseIdleConnections()
	}
	return direct, protected, cache
}
