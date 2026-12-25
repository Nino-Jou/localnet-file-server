package server

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"file-server/internal/version"

	qrcode "github.com/skip2/go-qrcode"
)

// shareBaseURL 返回对外可访问的基础地址（不含结尾斜杠）。
// 优先使用配置的 public_url；否则用请求的 Host（若像局域网地址）或本机局域网 IP + 端口。
func (s *Server) shareBaseURL(r *http.Request) string {
	if u := strings.TrimSpace(s.publicURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	// 若客户端访问的 Host 不是回环地址（即手机/局域网访问），直接沿用，最准确。
	if host := hostOnly(r.Host); host != "" && !isLoopback(host) {
		return "http://" + r.Host
	}
	// 否则用本机局域网 IP + 监听端口。
	if ip := lanIP(); ip != "" {
		return "http://" + net.JoinHostPort(ip, s.port)
	}
	// 拿不到局域网 IP 时退回配置端口 + localhost。
	if s.port != "" {
		return "http://127.0.0.1:" + s.port
	}
	return "http://" + r.Host
}

func hostOnly(h string) string {
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func isLoopback(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "localhost" || host == "" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// lanIP 返回本机的局域网 IPv4 地址（优先 192.168/10./172.16-31）。
func lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, ifi := range ifaces {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			if ip4.IsPrivate() {
				return ip4.String()
			}
			if fallback == "" {
				fallback = ip4.String()
			}
		}
	}
	return fallback
}

// infoHandler 返回服务基础信息（地址、版本、根目录），供前端使用。
func (s *Server) infoHandler(w http.ResponseWriter, r *http.Request) {
	base := s.shareBaseURL(r)
	writeOK(w, map[string]string{
		"name":    version.AppName,
		"version": version.Version,
		"base":    base,
		"root":    s.rootDir,
	})
}

// qrcodeHandler 生成二维码 PNG。
// 参数：text（要编码的内容，必填）；size（像素，默认 320，范围 80~1024）。
func (s *Server) qrcodeHandler(w http.ResponseWriter, r *http.Request) {
	text := r.URL.Query().Get("text")
	if text == "" {
		http.Error(w, "Lost text param", http.StatusBadRequest)
		return
	}
	size := 320
	if v := r.URL.Query().Get("size"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			size = n
		}
	}
	if size < 80 {
		size = 80
	}
	if size > 1024 {
		size = 1024
	}
	png, err := qrcode.Encode(text, qrcode.Medium, size)
	if err != nil {
		http.Error(w, "Generate QR failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
