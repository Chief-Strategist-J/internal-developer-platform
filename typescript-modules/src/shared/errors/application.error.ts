export interface ApplicationErrorOptions {
  readonly cause?: unknown;
  readonly errorKind?: string;
  readonly fingerprint?: string;
}

export class ApplicationError extends Error {
  public readonly statusCode: number;
  public readonly code: string;
  public readonly details?: Record<string, unknown> | undefined;
  public readonly errorKind?: string | undefined;
  public readonly fingerprint?: string | undefined;

  constructor(
    message: string,
    statusCode = 500,
    code = "INTERNAL_SERVER_ERROR",
    details?: Record<string, unknown> | undefined,
    options?: ApplicationErrorOptions
  ) {
    super(message, options?.cause !== undefined ? { cause: options.cause } : undefined);
    this.name = "ApplicationError";
    this.statusCode = statusCode;
    this.code = code;
    this.details = details;
    this.errorKind = options?.errorKind;
    this.fingerprint = options?.fingerprint;
    Object.setPrototypeOf(this, ApplicationError.prototype);
  }
}
