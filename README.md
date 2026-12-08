<div align="center">
  <img src="https://raw.githubusercontent.com/chromedp/logo/main/chromedp.svg" alt="chromedp logo" height="120">
</div>

<div align="center">
  <a href="#installing" title="Installing">Installing</a> |
  <a href="#using" title="Using">Using</a> |
  <a href="https://github.com/chromedp/chromedp" title="chromedp">chromedp</a>
</div>

<br/>

`chromedp-proxy` is a simple command-line tool to proxy and log [Chrome
DevTools Protocol][devtools-protocol] sessions sent from a CDP client to a CDP
browser session. `chromedp-proxy` captures and (by default) logs all of the
WebSocket messages sent during a CDP session between a remote and local
endpoint, and can be used to expose a CDP browser listening on localhost to a
remote endpoint.

[![Go Reference][goref-chromedp-proxy-status]][goref-chromedp-proxy]
[![Discord Discussion][discord-status]][discord]

`chromedp-proxy` is mainly used to capture and debug the wireline protocol sent
from DevTools/Selenium/Puppeteer to Chrome/Chromium/headless_shell/etc. It was
originally written for debugging wireline problems/issues with the
[`chromedp`][chromedp] project.

## Installing

Install in the usual Go way:

```sh
$ go get -u github.com/b-runz/chromedp-proxy
```

## Using

By default, `chromedp-proxy` listens on `localhost:9223` and proxies
requests to/from `localhost:9222`:

```sh
$ chromedp-proxy
```

`chromedp-proxy` can also be used to expose a local Chrome instance on an
external address/port:

```sh
$ chromedp-proxy -l 192.168.1.10:9222
```

Requests to the remote are made with the remote address as the `Host` header,
and the `webSocketDebuggerUrl` fields in the DevTools HTTP endpoints (`/json*`)
are rewritten to the address the client connected to, so clients are always
handed a URL they can actually dial.

### Command-line options

```sh
$ ./chromedp-proxy -help
Usage of ./chromedp-proxy:
  -l string
    	listen address (default "localhost:9223")
  -r string
    	remote address (default "localhost:9222")
```

[devtools-protocol]: https://chromedevtools.github.io/devtools-protocol/
[chromedp]: https://github.com/chromedp

[goref-chromedp-proxy]: https://pkg.go.dev/github.com/chromedp/chromedp-proxy
[goref-chromedp-proxy-status]: https://pkg.go.dev/badge/github.com/chromedp/chromedp-proxy.svg
[discord]: https://discord.gg/WDWAgXwJqN "Discord Discussion"
[discord-status]: https://img.shields.io/discord/829150509658013727.svg?label=Discord&logo=Discord&colorB=7289da&style=flat-square "Discord Discussion"
