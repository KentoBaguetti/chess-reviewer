import { useEffect, useState } from "react";
import type { AnchorHTMLAttributes } from "react";

const readLocation = () => {
  const { pathname, search } = window.location;
  return (pathname.endsWith("/index.html") ? "/" : pathname) + search;
};

export function navigate(to: string, replace = false) {
  if (readLocation() === to) return;
  if (replace) window.history.replaceState(null, "", to);
  else window.history.pushState(null, "", to);
  window.dispatchEvent(new PopStateEvent("popstate"));
  window.scrollTo(0, 0);
}

export function useLocation() {
  const [path, setPath] = useState(readLocation);
  useEffect(() => {
    const update = () => setPath(readLocation());
    window.addEventListener("popstate", update);
    return () => window.removeEventListener("popstate", update);
  }, []);
  return path;
}

export type LinkProps = AnchorHTMLAttributes<HTMLAnchorElement> & { href: string };

export function Link({ href, onClick, ...props }: LinkProps) {
  return (
    <a {...props} href={href} onClick={(event) => {
      onClick?.(event);
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
      event.preventDefault();
      navigate(href);
    }} />
  );
}
