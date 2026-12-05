// Injected into a preview page by the preview gateway.
//
// A client side router builds its addresses for a site that lives at the
// root of a domain. The preview is served under /preview/{token}/ instead,
// so every route the router writes has to stay inside that path. This shim
// lets the router write the address it wants, hands the router the path
// without the prefix, and gives the address back to the preview path once
// the router is done.
(function () {
  // Replaced by the gateway with the JSON encoded preview path and with the
  // flag that tells whether the bundle ships a client side router.
  var root = __LOOPLITE_PREFIX__;
  var routed = __LOOPLITE_ROUTED__;

  var h = window.history;
  var loc = window.location;
  if (!root || !h || typeof h.pushState !== "function" || typeof h.replaceState !== "function") {
    return;
  }

  var family = "/preview/";
  var originalPush = h.pushState;
  var originalReplace = h.replaceState;
  var listen = window.addEventListener;
  var pending = false;
  var booting = false;

  // The address is inside the preview when it is the preview path itself or
  // a file below it.
  function inside(pathname) {
    return pathname === root || pathname.indexOf(root + "/") === 0;
  }

  // A history write that names a path outside the preview. The write itself
  // has to happen, because a router reads the address right after it.
  function leaks(args) {
    if (args.length < 3 || args[2] == null) {
      return false;
    }
    try {
      var url = new URL(String(args[2]), document.baseURI);
      return url.origin === loc.origin && !inside(url.pathname);
    } catch (err) {
      return false;
    }
  }

  // Take the prefix off the address, so a router boots on its own path.
  function strip() {
    if (!inside(loc.pathname)) {
      return;
    }
    originalReplace.call(h, h.state, "", (loc.pathname.slice(root.length) || "/") + loc.search + loc.hash);
  }

  // Give the address back to the preview path.
  function restore() {
    pending = false;
    booting = false;
    if (!inside(loc.pathname)) {
      originalReplace.call(h, h.state, "", root + loc.pathname + loc.search + loc.hash);
    }
  }

  function later() {
    if (pending) {
      return;
    }
    pending = true;
    // A task, not a microtask: browsers run microtasks between event
    // listeners, and every popstate listener must see the unprefixed path.
    setTimeout(restore, 0);
  }

  // Same rule as the gateway's stray navigation redirect: a page on this
  // origin outside every preview path belongs to this preview.
  function stray(url) {
    return url.protocol === loc.protocol && url.host === loc.host && !inside(url.pathname) && url.pathname.indexOf(family) !== 0;
  }

  // The redirect needs a Referer under the preview path, which the address
  // lacks while unprefixed and noreferrer links never send.
  function leave(url, replacing) {
    restore();
    var target = root + url.pathname + url.search + url.hash;
    if (replacing) {
      loc.replace(target);
    } else {
      loc.assign(target);
    }
  }

  h.pushState = function () {
    restore();
    var out = originalPush.apply(this, arguments);
    if (leaks(arguments)) {
      later();
    }
    return out;
  };

  h.replaceState = function () {
    var out = originalReplace.apply(this, arguments);
    if (booting || leaks(arguments)) {
      later();
    }
    return out;
  };

  window.addEventListener("popstate", function () {
    strip();
    later();
  }, true);

  window.addEventListener("click", function (e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
      return;
    }
    var link = e.target && e.target.closest ? e.target.closest("a[href]") : null;
    if (!link || link.hasAttribute("download")) {
      return;
    }
    var target = link.getAttribute("target");
    if (target && target !== "_self") {
      return;
    }
    var url;
    try {
      url = new URL(link.getAttribute("href"), document.baseURI);
    } catch (err) {
      return;
    }
    if (!stray(url)) {
      return;
    }
    e.preventDefault();
    leave(url, false);
  });

  var nav = window.navigation;
  if (nav && typeof nav.addEventListener === "function") {
    nav.addEventListener("navigate", function (e) {
      var destination = e.destination;
      if (!e.cancelable || destination.sameDocument || e.formData || e.downloadRequest != null || e.navigationType === "traverse") {
        return;
      }
      var url;
      try {
        url = new URL(destination.url);
      } catch (err) {
        return;
      }
      if (!stray(url)) {
        return;
      }
      e.preventDefault();
      leave(url, e.navigationType !== "push");
    });
  }

  if (routed && inside(loc.pathname)) {
    strip();
    booting = true;
    // Routers may start well after load (dynamic imports, awaited requests).
    // One that resumes its own history state never writes, but every router
    // listens for popstate right after reading the address; either ends the
    // boot. The timer only bounds bundles whose router never starts.
    window.addEventListener = function (type) {
      if (booting && type === "popstate") {
        later();
      }
      return listen.apply(this == null ? window : this, arguments);
    };
    listen.call(window, "load", function () {
      setTimeout(function () {
        if (booting) {
          restore();
        }
      }, 10000);
    });
  }
})();
