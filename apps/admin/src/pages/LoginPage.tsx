import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import { api, ApiError, setAuthToken } from "@/lib/api";
import { auth, googleProvider } from "@/lib/firebase";
import { useAuthStore } from "@/store/authStore";
import { ensureSessionValidated } from "@/hooks/useAuth";
import { FirebaseError } from "firebase/app";
import { signInWithEmailAndPassword, signInWithPopup } from "firebase/auth";
import { useState } from "react";
import { Navigate, useNavigate } from "react-router-dom";

interface FirebaseExchangeData {
  user_id: string;
  access_token: string;
  refresh_token: string;
  expires_at: string;
  refresh_expires_at: string;
  requires_profile_completion: boolean;
  created: boolean;
}

interface FirebaseExchangeResponse {
  success: boolean;
  data: FirebaseExchangeData;
}

const ADMIN_DENIED_MESSAGE = "Access denied. This account does not have admin privileges.";
const PROFILE_COMPLETION_DENIED_MESSAGE =
  "This account needs profile completion before admin access can be granted.";

export function LoginPage() {
  const { user } = useAuthStore();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [isGoogleLoading, setIsGoogleLoading] = useState(false);
  const anyLoading = isLoading || isGoogleLoading;

  if (user?.isAdmin) {
    return <Navigate to="/" replace />;
  }

  // Shared by both password and Google flows: exchange a Firebase ID token
  // for a backend admin session. Both providers hit the same backend
  // endpoint because backend token verification is provider-agnostic.
  const exchangeFirebaseToken = async (idToken: string) => {
    const exchangeResp = await api.post<FirebaseExchangeResponse>(
      "/api/v1/auth/firebase/exchange",
      { firebase_id_token: idToken },
    );
    const exchange = exchangeResp.data;

    if (exchange.requires_profile_completion) {
      throw new Error("PROFILE_COMPLETION_REQUIRED");
    }
    if (!exchange.access_token || !exchange.refresh_token) {
      throw new Error("INVALID_SESSION");
    }

    setAuthToken(exchange.access_token);

    // Delegate session establishment to the single canonical validation
    // authority: it owns /users/me, /admin/me, the AdminUser mapping and the
    // publication of user + sessionToken into authStore.
    const session = await ensureSessionValidated();

    if (session.status !== "validated") {
      // The credential changed while it was being validated, so no session was
      // published for this login.
      throw new Error("INVALID_SESSION");
    }

    // Authorization is still decided here, with the existing user-facing
    // semantics: a non-admin account must not remain logged in.
    if (!session.user.isAdmin) {
      useAuthStore.getState().signOut();
      throw new Error("NOT_ADMIN");
    }

    navigate("/", { replace: true });
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setIsLoading(true);

    try {
      const credential = await signInWithEmailAndPassword(auth, email, password);
      const idToken = await credential.user.getIdToken();
      await exchangeFirebaseToken(idToken);
    } catch (err) {
      setAuthToken(""); // clear on failure
      console.error("Login error:", err);
      if (err instanceof ApiError && err.status === 403) {
        setError(ADMIN_DENIED_MESSAGE);
      } else if (err instanceof Error && err.message === "PROFILE_COMPLETION_REQUIRED") {
        setError(PROFILE_COMPLETION_DENIED_MESSAGE);
      } else if (err instanceof Error && err.message === "NOT_ADMIN") {
        setError(ADMIN_DENIED_MESSAGE);
      } else if (err instanceof Error && err.message === "INVALID_SESSION") {
        setError("Login failed. The backend did not return a valid admin session.");
      } else if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError("Invalid email or password. Please try again.");
      }
    } finally {
      setIsLoading(false);
    }
  };

  const handleGoogleSignIn = async () => {
    setError("");
    setIsGoogleLoading(true);

    try {
      const credential = await signInWithPopup(auth, googleProvider);
      const idToken = await credential.user.getIdToken();
      await exchangeFirebaseToken(idToken);
    } catch (err) {
      setAuthToken(""); // clear on failure
      if (
        err instanceof FirebaseError &&
        (err.code === "auth/popup-closed-by-user" || err.code === "auth/cancelled-popup-request")
      ) {
        // User closed the popup â€” stay silent, remain on login page
      } else {
        console.error("Google login error:", err);
        if (err instanceof ApiError && err.status === 403) {
          setError(ADMIN_DENIED_MESSAGE);
        } else if (err instanceof Error && err.message === "PROFILE_COMPLETION_REQUIRED") {
          setError(PROFILE_COMPLETION_DENIED_MESSAGE);
        } else if (err instanceof Error && err.message === "NOT_ADMIN") {
          setError(ADMIN_DENIED_MESSAGE);
        } else if (err instanceof Error && err.message === "INVALID_SESSION") {
          setError("Login failed. The backend did not return a valid admin session.");
        } else if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError("Login dengan Google gagal. Coba lagi.");
        }
      }
    } finally {
      setIsGoogleLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-surface-muted px-4">
      <div className="w-full max-w-md">
        {/* Logo */}
        <div className="text-center mb-8">
          <h1>
            <img src="/app_logo_text.png" alt="HiShumi" className="mx-auto h-12 w-auto" />
          </h1>
          <p className="text-muted-foreground mt-2">Admin Dashboard</p>
        </div>

        {/* Login Card */}
        <div className="bg-surface rounded-lg shadow-lg border border-border p-8">
          <h2 className="text-2xl font-bold text-foreground mb-6">Sign In</h2>

          {error && (
            <div className="mb-4 rounded-lg bg-destructive-bg border border-destructive p-3">
              <p className="text-sm text-destructive">{error}</p>
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <Input
              type="email"
              label="Email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
              disabled={anyLoading}
              placeholder="admin@example.com"
            />

            <Input
              type="password"
              label="Password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              disabled={anyLoading}
              placeholder="••••••••"
            />

            {/* Submit Button */}
            <Button type="submit" className="w-full" isLoading={isLoading} disabled={anyLoading}>
              Sign In
            </Button>
          </form>

          {/* Divider */}
          <div className="flex items-center my-5">
            <div className="flex-1 border-t border-border" />
            <span className="px-3 type-caption">atau</span>
            <div className="flex-1 border-t border-border" />
          </div>

          {/* Google Sign In */}
          <Button
            type="button"
            variant="secondary"
            className="w-full gap-2"
            isLoading={isGoogleLoading}
            disabled={anyLoading}
            onClick={handleGoogleSignIn}
          >
            {!isGoogleLoading && (
              <svg width="18" height="18" viewBox="0 0 18 18" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
                <path
                  d="M17.64 9.2c0-.637-.057-1.251-.164-1.84H9v3.481h4.844c-.209 1.125-.843 2.078-1.796 2.717v2.258h2.908c1.702-1.567 2.684-3.874 2.684-6.615z"
                  fill="#4285F4"
                />
                <path
                  d="M9 18c2.43 0 4.467-.806 5.956-2.18l-2.908-2.259c-.806.54-1.837.86-3.048.86-2.344 0-4.328-1.584-5.036-3.711H.957v2.332A8.997 8.997 0 0 0 9 18z"
                  fill="#34A853"
                />
                <path
                  d="M3.964 10.71A5.41 5.41 0 0 1 3.682 9c0-.593.102-1.17.282-1.71V4.958H.957A8.996 8.996 0 0 0 0 9c0 1.452.348 2.827.957 4.042l3.007-2.332z"
                  fill="#FBBC05"
                />
                <path
                  d="M9 3.58c1.321 0 2.508.454 3.44 1.345l2.582-2.58C13.463.891 11.426 0 9 0A8.997 8.997 0 0 0 .957 4.958L3.964 6.29C4.672 4.163 6.656 3.58 9 3.58z"
                  fill="#EA4335"
                />
              </svg>
            )}
            Masuk dengan Google
          </Button>

          {/* Footer */}
          <div className="mt-6 text-center">
            <p className="type-caption">Admin access only. Contact your administrator if you need access.</p>
          </div>
        </div>

        {/* Version Info */}
        <p className="text-center type-secondary mt-6">HiShumi Admin Dashboard v1.0.0</p>
      </div>
    </div>
  );
}
