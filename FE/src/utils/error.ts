export function getErrorMessage(
  err: unknown,
  fallback = 'Unknown error'
): string {
  if (typeof err === 'object' && err !== null) {
    const record = err as Record<string, unknown>;
    const response = record.response as
      | { data?: { error?: unknown; message?: unknown } }
      | undefined;
    if (typeof response?.data?.error === 'string' && response.data.error) {
      return response.data.error;
    }
    if (typeof response?.data?.message === 'string' && response.data.message) {
      return response.data.message;
    }
    if (typeof record.reason === 'string' && record.reason) {
      return record.reason;
    }
    const data = record.data as { message?: unknown } | undefined;
    if (typeof data?.message === 'string' && data.message) {
      return data.message;
    }
    if (typeof record.message === 'string' && record.message) {
      return record.message;
    }
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}

export function getErrorCode(err: unknown): number | undefined {
  if (typeof err === 'object' && err !== null && 'code' in err) {
    const code = (err as { code?: unknown }).code;
    if (typeof code === 'number') return code;
  }
  return undefined;
}
