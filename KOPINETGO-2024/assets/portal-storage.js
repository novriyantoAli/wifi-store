/**
 * Portal storage guard — the portal page stores nothing on the device (D10,
 * AC-STORE-012).
 *
 * The vendor template script (assets/app.min.js) reads `document.cookie` for its
 * prayer-time, chat, and store widgets and reads `localStorage['cart']` at load,
 * so this script runs before any other page script and makes both inert: cookie
 * reads return empty, cookie writes are dropped, and web storage is an in-memory
 * object that never reaches the device. The Captive Session id travels in the
 * URL instead (ADR 0003).
 */
(function () {
  try {
    Object.defineProperty(document, "cookie", {
      configurable: true,
      get: function () {
        return "";
      },
      set: function () {}
    });
  } catch (error) {
    // engines that refuse the override keep their own cookie jar; the portal
    // client never reads or writes it
  }

  function memoryStorage() {
    var data = {};
    return {
      getItem: function (key) {
        return Object.prototype.hasOwnProperty.call(data, key) ? data[key] : null;
      },
      setItem: function (key, value) {
        data[String(key)] = String(value);
      },
      removeItem: function (key) {
        delete data[String(key)];
      },
      clear: function () {
        data = {};
      },
      key: function (index) {
        return Object.keys(data)[index] || null;
      },
      get length() {
        return Object.keys(data).length;
      }
    };
  }

  var localStore = memoryStorage();
  var sessionStore = memoryStorage();
  try {
    Object.defineProperty(window, "localStorage", {
      configurable: true,
      get: function () {
        return localStore;
      }
    });
    Object.defineProperty(window, "sessionStorage", {
      configurable: true,
      get: function () {
        return sessionStore;
      }
    });
  } catch (error) {
    // engines that refuse the override keep their own storage; the portal
    // client does not use it
  }
})();
