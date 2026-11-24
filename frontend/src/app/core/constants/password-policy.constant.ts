export interface PasswordPolicy {
  readonly minLength: number;
  readonly requireUppercase: boolean;
  readonly requireLowercase: boolean;
  readonly requireDigit: boolean;
  readonly requireSymbol: boolean;
}

/**
 * Fuente única de verdad para la política de contraseñas en el frontend.
 * Replicada exactamente desde backend/platform/auth/password.go:
 * Mínimo 12 caracteres, al menos 1 mayúscula, 1 minúscula, 1 número y 1 símbolo.
 */
export const PASSWORD_POLICY: PasswordPolicy = {
  minLength: 12,
  requireUppercase: true,
  requireLowercase: true,
  requireDigit: true,
  requireSymbol: true,
};

export interface PasswordValidationResult {
  valid: boolean;
  hasMinLength: boolean;
  hasUpper: boolean;
  hasLower: boolean;
  hasDigit: boolean;
  hasSymbol: boolean;
  errors: string[];
}

export function validatePasswordPolicy(password: string): PasswordValidationResult {
  const pwd = password || '';
  const hasMinLength = pwd.length >= PASSWORD_POLICY.minLength;
  const hasUpper = /[A-Z]/.test(pwd);
  const hasLower = /[a-z]/.test(pwd);
  const hasDigit = /[0-9]/.test(pwd);
  // Coincide con unicode.IsPunct(ch) || unicode.IsSymbol(ch) de Go
  const hasSymbol = /[\p{P}\p{S}]/u.test(pwd);

  const errors: string[] = [];
  if (!hasMinLength) {
    errors.push(`Al menos ${PASSWORD_POLICY.minLength} caracteres`);
  }
  if (!hasUpper) {
    errors.push('Al menos una letra mayúscula');
  }
  if (!hasLower) {
    errors.push('Al menos una letra minúscula');
  }
  if (!hasDigit) {
    errors.push('Al menos un número');
  }
  if (!hasSymbol) {
    errors.push('Al menos un símbolo (ej. !@#$%^&*)');
  }

  return {
    valid: hasMinLength && hasUpper && hasLower && hasDigit && hasSymbol,
    hasMinLength,
    hasUpper,
    hasLower,
    hasDigit,
    hasSymbol,
    errors,
  };
}
