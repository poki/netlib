package testproxy

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
)

type Server struct {
	URL string

	server *httptest.Server

	mutex       sync.Mutex
	connections []*net.UDPConn
	interrupts  map[string]bool
}

func Start() *Server {
	proxy := &Server{
		interrupts: make(map[string]bool),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/create", proxy.create)
	mux.HandleFunc("/uninterrupt", proxy.uninterrupt)

	proxy.server = httptest.NewServer(cors(mux))
	proxy.URL = proxy.server.URL
	return proxy
}

func (p *Server) Close() {
	p.server.Close()

	p.mutex.Lock()
	defer p.mutex.Unlock()

	for _, conn := range p.connections {
		_ = conn.Close()
	}
}

func (p *Server) create(w http.ResponseWriter, r *http.Request) {
	id := connectionID(r.FormValue("from"), r.FormValue("to"))
	address := r.FormValue("address")
	if address == "" {
		address = "127.0.0.1"
	}
	port := r.FormValue("port")

	laddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	raddr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(address, port))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	conn, err := net.ListenUDP("udp", laddr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	p.mutex.Lock()
	p.connections = append(p.connections, conn)
	p.mutex.Unlock()

	_, lport, _ := net.SplitHostPort(conn.LocalAddr().String())
	_, _ = w.Write([]byte(lport))

	go p.relay(id, conn, raddr)
}

func (p *Server) relay(id string, conn *net.UDPConn, raddr *net.UDPAddr) {
	defer conn.Close() //nolint:errcheck

	buffer := make([]byte, 65_535)
	var remote *net.UDPAddr
	for {
		n, addr, err := conn.ReadFromUDP(buffer)
		if err != nil {
			break
		}

		if addr.Port != raddr.Port {
			remote = addr
		}
		if remote == nil {
			continue
		}

		recipient := remote
		if addr.Port == remote.Port {
			recipient = raddr
		}

		p.mutex.Lock()
		interrupted := p.interrupts[id]
		p.mutex.Unlock()
		if interrupted {
			continue
		}

		if _, err := conn.WriteToUDP(buffer[:n], recipient); err != nil {
			break
		}
	}
}

func connectionID(a, b string) string {
	return min(a, b) + "-" + max(a, b)
}

// Interrupt blocks both directions of a peer connection.
func (p *Server) Interrupt(a, b string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.interrupts[connectionID(a, b)] = true
}

func (p *Server) ResumeURL(a, b string) string {
	return p.URL + "/uninterrupt?id=" + connectionID(a, b)
}

func (p *Server) uninterrupt(w http.ResponseWriter, r *http.Request) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	delete(p.interrupts, r.FormValue("id"))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			return
		}
		next.ServeHTTP(w, r)
	})
}
