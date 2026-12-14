export class ApiError extends Error {
  constructor(message, status, code, details = []) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export async function apiRequest(path, options = {}) {
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), options.timeoutMs || 15000);

  try {
    const res = await fetch(path, {
      method: options.method || "GET",
      credentials: "include",
      headers: {
        ...(options.body ? { "Content-Type": "application/json" } : {}),
        ...(options.headers || {}),
      },
      body: options.body ? JSON.stringify(options.body) : undefined,
      signal: controller.signal,
    });

    const contentType = res.headers.get("content-type") || "";
    const isJson = contentType.includes("application/json");
    const payload = isJson ? await res.json() : null;

    if (!res.ok) {
      const errObj = payload && payload.error ? payload.error : {};
      throw new ApiError(
        errObj.message || `Request failed with status ${res.status}`,
        res.status,
        errObj.code || "request_failed",
        errObj.details || []
      );
    }

    return payload;
  } catch (err) {
    if (err instanceof ApiError) {
      throw err;
    }
    if (err && err.name === "AbortError") {
      throw new ApiError("Request timed out contacting API server", 504, "timeout");
    }
    throw new ApiError(err?.message || "Network error contacting API server", 0, "network_error");
  } finally {
    clearTimeout(timeoutId);
  }
}
