const path = window.location.pathname;
const match = path.match(/^\/t\/([^/]+)\/?$/);
if (path === "/t" || (match && match[1] !== "index.html")) {
  const room = match ? encodeURIComponent(decodeURIComponent(match[1])) : null;
  const query = room ? "?room=" + room : window.location.search;
  window.location.replace("/t/index.html" + query + window.location.hash);
} else {
  window.location.replace("/");
}
