import { useEffect, useRef } from "react";
import { initGoogleAuth, renderSignInButton } from "../auth";

// Renders the official GIS button. Track H is responsible for deciding where
// (and when) this is mounted; we don't render anywhere by default.
export function SignInButton({ clientId }: { clientId: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let cancelled = false;
    (async () => {
      await initGoogleAuth(clientId);
      if (cancelled || !ref.current) return;
      renderSignInButton(ref.current);
    })();
    return () => {
      cancelled = true;
    };
  }, [clientId]);
  return <div ref={ref} className="gis-btn" />;
}
