// chromedp-proxy provides a cli utility that will proxy requests from a Chrome
// DevTools Protocol client to a browser instance.
//
// chromedp-proxy is particularly useful for recording events/data from
// Selenium (ChromeDriver), Chrome DevTools in the browser, or for debugging
// remote application instances compatible with the devtools protocol.
//
// Please see README.md for more information on using chromedp-proxy.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
)

func main() {
	listen := flag.String("l", "localhost:9223", "listen address")
	remote := flag.String("r", "localhost:9222", "remote address")
	flag.Parse()
	if err := run(context.Background(), *listen, *remote); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, listen, remote string) error {
	mux := http.NewServeMux()
	// Chrome only accepts IP addresses or localhost in the Host header, so
	// rewrite whatever DNS name the client used to the local target.
	simplep := httputil.NewSingleHostReverseProxy(&url.URL{
		Scheme: "http",
		Host:   remote,
	})
	director := simplep.Director
	simplep.Director = func(outreq *http.Request) {
		clientHost := outreq.Host
		director(outreq)
		outreq.Host = remote
		*outreq = *outreq.WithContext(context.WithValue(outreq.Context(), ctxClientHost, clientHost))
	}
	simplep.ModifyResponse = func(res *http.Response) error {
		if !strings.HasPrefix(res.Request.URL.Path, "/json") {
			return nil
		}
		clientHost, _ := res.Request.Context().Value(ctxClientHost).(string)
		if clientHost == "" {
			clientHost = listen
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		out := rewriteDebuggerURLs(body, clientHost)
		res.Body = io.NopCloser(bytes.NewReader(out))
		res.ContentLength = int64(len(out))
		res.Header.Set("Content-Length", strconv.Itoa(len(out)))
		return nil
	}
	mux.Handle("/json", simplep)
	mux.Handle("/json/", simplep)
	mux.Handle("/", simplep)
	mux.HandleFunc("/devtools/", func(res http.ResponseWriter, req *http.Request) {
		id := path.Base(req.URL.Path)
		if _, err := checkVersion(ctx, remote); err != nil {
			http.Error(res, fmt.Sprintf("version error, got: %v", err), http.StatusBadGateway)
			return
		}
		endpoint := "ws://" + remote + path.Join(path.Dir(req.URL.Path), id)
		// connect outgoing websocket
		out, pres, err := wsDialer.Dial(endpoint, nil)
		if err != nil {
			http.Error(res, fmt.Sprintf("could not connect to %s, got: %v", endpoint, err), http.StatusBadGateway)
			return
		}
		defer pres.Body.Close()
		defer out.Close()
		// connect incoming websocket
		in, err := wsUpgrader.Upgrade(res, req, nil)
		if err != nil {
			return
		}
		defer in.Close()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		errc := make(chan error, 1)
		go proxyWS(ctx, in, out, errc)
		go proxyWS(ctx, out, in, errc)
		<-errc
	})
	return http.ListenAndServe(listen, mux)
}

// ctxClientHost carries the Host header the client originally sent, which is
// the address the client can actually reach us on.
type ctxKey int

const ctxClientHost ctxKey = iota

const (
	incomingBufferSize = 10 * 1024 * 1024
	outgoingBufferSize = 25 * 1024 * 1024
)

var wsUpgrader = &websocket.Upgrader{
	ReadBufferSize:  incomingBufferSize,
	WriteBufferSize: outgoingBufferSize,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

var wsDialer = &websocket.Dialer{
	ReadBufferSize:  outgoingBufferSize,
	WriteBufferSize: incomingBufferSize,
}

// proxyWS proxies in and out messages for a websocket connection. Any error
// encountered will be sent to errc.
func proxyWS(ctx context.Context, in, out *websocket.Conn, errc chan error) {
	var mt int
	var buf []byte
	var err error
	for {
		select {
		default:
			mt, buf, err = in.ReadMessage()
			if err != nil {
				errc <- err
				return
			}
			err = out.WriteMessage(mt, buf)
			if err != nil {
				errc <- err
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// checkVersion retrieves the version information for the remote endpoint, and
// formats it appropriately.
func checkVersion(ctx context.Context, remote string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+remote+"/json/version", nil)
	if err != nil {
		return nil, err
	}
	cl := &http.Client{}
	res, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := ioutil.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var v map[string]string
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("expected json result: %w", err)
	}
	return body, nil
}

// rewriteDebuggerURLs rewrites the authority of every webSocketDebuggerUrl in
// a DevTools JSON response to addr, the address the client actually connected
// to. Chrome derives that URL from the Host header it received, which this
// proxy overwrites with the remote address, so without this rewrite clients
// are handed a URL pointing at the proxy's upstream (e.g. 127.0.0.1:9223)
// instead of the proxy itself.
func rewriteDebuggerURLs(body []byte, addr string) []byte {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return body
	}
	rewrite := func(v any) any {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		if s, ok := m["webSocketDebuggerUrl"].(string); ok {
			if u, err := url.Parse(s); err == nil && u.Host != "" {
				u.Host = addr
				m["webSocketDebuggerUrl"] = u.String()
			}
		}
		return m
	}
	switch t := raw.(type) {
	case map[string]any:
		raw = rewrite(t)
	case []any:
		for i, e := range t {
			t[i] = rewrite(e)
		}
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return body
	}
	return out
}
