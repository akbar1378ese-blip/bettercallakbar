package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

var trustedProxyCache struct {
	mu      sync.RWMutex
	value   string
	expires time.Time
}

func trustedProxyCIDRsCached() string {
	now := time.Now()
	trustedProxyCache.mu.RLock()
	if now.Before(trustedProxyCache.expires) {
		value := trustedProxyCache.value
		trustedProxyCache.mu.RUnlock()
		return value
	}
	trustedProxyCache.mu.RUnlock()

	value := "127.0.0.1/32,::1/128"
	func() {
		defer func() { _ = recover() }()
		if configured, err := (&service.SettingService{}).GetTrustedProxyCIDRs(); err == nil && strings.TrimSpace(configured) != "" {
			value = configured
		}
	}()

	trustedProxyCache.mu.Lock()
	trustedProxyCache.value = value
	trustedProxyCache.expires = now.Add(15 * time.Second)
	trustedProxyCache.mu.Unlock()
	return value
}

func ClientIP(c *gin.Context) string {
	remote, ok := parseIP(c.Request.RemoteAddr)
	if !ok {
		return ""
	}

	if trustedProxy(remote) {
		if real, ok := parseIP(c.GetHeader("X-Real-IP")); ok {
			return real.String()
		}
		for part := range strings.SplitSeq(c.GetHeader("X-Forwarded-For"), ",") {
			if forwarded, ok := parseIP(part); ok {
				return forwarded.String()
			}
		}
	}
	return remote.String()
}

func parseIP(value string) (netip.Addr, bool) {
	candidate := strings.TrimSpace(value)
	if candidate == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(candidate); err == nil {
		return addr.Unmap(), true
	}
	if host, _, err := net.SplitHostPort(candidate); err == nil {
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr.Unmap(), true
		}
	}
	if strings.Count(candidate, ":") == 1 {
		if host, _, err := net.SplitHostPort("[" + candidate + "]"); err == nil {
			if addr, err := netip.ParseAddr(host); err == nil {
				return addr.Unmap(), true
			}
		}
	}
	return netip.Addr{}, false
}

func trustedProxy(addr netip.Addr) bool {
	list := trustedProxyCIDRsCached()
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(item); err == nil {
			if prefix.Contains(addr) {
				return true
			}
			continue
		}
		if ip, err := netip.ParseAddr(item); err == nil && ip.Unmap() == addr {
			return true
		}
	}
	return false
}

func PanelRequestGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := ClientIP(c)
		if ip != "" && !service.GetSecurityMonitor().AllowRequest(ip) {
			c.Header("Retry-After", "10")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"success": false,
				"msg":     "too many requests",
			})
			return
		}
		c.Next()
	}
}
