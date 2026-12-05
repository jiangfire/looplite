// Injected into a preview page by the preview gateway.
//
// The page runs on the origin that serves the preview, but its API lives
// somewhere else. This shim moves every outgoing call that does not belong
// to the preview itself over to the backend origin, keeping path and query
// untouched. Static files under the preview path stay where they are.
(function () {
  var backend = window.__LOOPLITE_PREVIEW_BACKEND__;
  if (!backend) {
    return;
  }

  var dest;
  try {
    dest = new URL(backend);
  } catch (err) {
    return;
  }
  if (dest.protocol !== "http:" && dest.protocol !== "https:") {
    return;
  }

  // Replaced by the gateway with the JSON encoded preview path.
  var prefix = __LOOPLITE_PREFIX__;

  // A URL that already points at the preview itself must not be moved.
  function isPreviewAsset(url) {
    if (url.origin !== location.origin) {
      return false;
    }
    if (!prefix) {
      return true;
    }
    return url.pathname === prefix || url.pathname.indexOf(prefix + "/") === 0;
  }

  // The address the request has to use instead of the given one. The input is
  // returned unchanged when it cannot be parsed or when it is not a network
  // address at all.
  function retarget(href) {
    if (href == null || href === "") {
      return href;
    }
    var url;
    try {
      url = new URL(String(href), location.href);
    } catch (err) {
      return href;
    }
    if (url.protocol !== "http:" && url.protocol !== "https:" && url.protocol !== "ws:" && url.protocol !== "wss:") {
      return href;
    }
    if (isPreviewAsset(url)) {
      return href;
    }
    var moved = new URL(url.href);
    if (url.protocol === "ws:" || url.protocol === "wss:") {
      moved.protocol = dest.protocol === "https:" ? "wss:" : "ws:";
    } else {
      moved.protocol = dest.protocol;
    }
    moved.host = dest.host;
    return moved.href;
  }

  // fetch, XHR, beacon, server sent events and websockets all end up in the
  // same place, so every transport of the page is patched the same way.
  function patchFetch() {
    var native = window.fetch;
    if (!native) {
      return;
    }
    window.fetch = function (input, init) {
      try {
        if (typeof Request !== "undefined" && Request.prototype && input instanceof Request) {
          var moved = retarget(input.url);
          if (moved !== input.url) {
            input = new Request(moved, input);
          }
        } else if (input != null) {
          input = retarget(input);
        }
      } catch (err) {
        // A broken address must not stop the request from going out.
      }
      return native.call(this, input, init);
    };
  }

  function patchXHR() {
    var native = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function (method, url) {
      if (arguments.length > 1 && url != null) {
        try {
          arguments[1] = retarget(url);
        } catch (err) {
          // Keep the original address when it cannot be parsed.
        }
      }
      return native.apply(this, arguments);
    };
  }

  function patchBeacon() {
    if (!navigator.sendBeacon) {
      return;
    }
    var native = navigator.sendBeacon.bind(navigator);
    navigator.sendBeacon = function (url, data) {
      return native(retarget(url), data);
    };
  }

  function patchEventSource() {
    if (!window.EventSource) {
      return;
    }
    var Native = window.EventSource;
    var Wrapped = function (url, options) {
      return new Native(retarget(url), options);
    };
    Wrapped.prototype = Native.prototype;
    Wrapped.CONNECTING = Native.CONNECTING;
    Wrapped.OPEN = Native.OPEN;
    Wrapped.CLOSED = Native.CLOSED;
    window.EventSource = Wrapped;
  }

  function patchWebSocket() {
    if (!window.WebSocket) {
      return;
    }
    var Native = window.WebSocket;
    var Wrapped = function (url, protocols) {
      return protocols === undefined ? new Native(retarget(url)) : new Native(retarget(url), protocols);
    };
    Wrapped.prototype = Native.prototype;
    Wrapped.CONNECTING = Native.CONNECTING;
    Wrapped.OPEN = Native.OPEN;
    Wrapped.CLOSING = Native.CLOSING;
    Wrapped.CLOSED = Native.CLOSED;
    window.WebSocket = Wrapped;
  }

  patchFetch();
  patchXHR();
  patchBeacon();
  patchEventSource();
  patchWebSocket();
})();
