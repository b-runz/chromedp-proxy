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
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"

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
		director(outreq)
		outreq.Host = remote
	}
	mux.Handle("/json", simplep)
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
