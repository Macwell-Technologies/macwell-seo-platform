import { cookies } from "next/headers";

const BACKEND_INTERNAL_URL = (process.env.BACKEND_INTERNAL_URL || "http://127.0.0.1:8086").replace(/\/$/, "");
const SESSION_COOKIE_NAME = "macwell_seo_session";

async function fetchBackendSSR(path, cookieValue) {
  if (!cookieValue) {
    return { status: 401, data: null, error: null };
  }

  try {
    const res = await fetch(`${BACKEND_INTERNAL_URL}${path}`, {
      method: "GET",
      headers: {
        Cookie: `${SESSION_COOKIE_NAME}=${cookieValue}`,
      },
      cache: "no-store",
    });
    const isJson = (res.headers.get("content-type") || "").includes("application/json");
    const data = isJson ? await res.json() : null;
    if (!res.ok) {
      return {
        status: res.status,
        data: null,
        error: data?.error?.message || `API returned ${res.status}`,
      };
    }
    return { status: res.status, data, error: null };
  } catch {
    return {
      status: 503,
      data: null,
      error: "Backend API is unreachable from frontend SSR server.",
    };
  }
}

export async function getServerSession() {
  const cookieStore = await cookies();
  const token = cookieStore.get(SESSION_COOKIE_NAME)?.value;
  if (!token) {
    return { user: null, backendError: null };
  }
  const result = await fetchBackendSSR("/api/v1/auth/me", token);
  if (result.status === 200 && result.data?.user) {
    return { user: result.data.user, backendError: null };
  }
  if (result.status === 401) {
    return { user: null, backendError: null };
  }
  return { user: null, backendError: result.error };
}

export async function fetchServerAuthedJSON(path) {
  const cookieStore = await cookies();
  const token = cookieStore.get(SESSION_COOKIE_NAME)?.value;
  return fetchBackendSSR(path, token);
}
