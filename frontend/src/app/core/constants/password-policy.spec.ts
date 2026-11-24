import { PASSWORD_POLICY, validatePasswordPolicy } from './password-policy.constant';

describe('Password Policy - Fuente Única de Verdad y Validación', () => {
  it('debe tener definida la política canónica con mínimo 12 caracteres y todos los requisitos de complejidad', () => {
    expect(PASSWORD_POLICY.minLength).toBe(12);
    expect(PASSWORD_POLICY.requireUppercase).toBe(true);
    expect(PASSWORD_POLICY.requireLowercase).toBe(true);
    expect(PASSWORD_POLICY.requireDigit).toBe(true);
    expect(PASSWORD_POLICY.requireSymbol).toBe(true);
  });

  describe('validatePasswordPolicy', () => {
    it('rechaza contraseñas con menos de 12 caracteres (paridad con casos backend ClaveDiez1! y ClaveOnce1!)', () => {
      const res10 = validatePasswordPolicy('ClaveDiez1!');
      expect(res10.valid).toBe(false);
      expect(res10.hasMinLength).toBe(false);
      expect(res10.errors).toContain('Al menos 12 caracteres');

      const res11 = validatePasswordPolicy('ClaveOnce1!');
      expect(res11.valid).toBe(false);
      expect(res11.hasMinLength).toBe(false);
    });

    it('rechaza contraseñas sin mayúscula (paridad con contrasena123!)', () => {
      const res = validatePasswordPolicy('contrasena123!');
      expect(res.valid).toBe(false);
      expect(res.hasUpper).toBe(false);
      expect(res.errors).toContain('Al menos una letra mayúscula');
    });

    it('rechaza contraseñas sin minúscula (paridad con CONTRASENA123!)', () => {
      const res = validatePasswordPolicy('CONTRASENA123!');
      expect(res.valid).toBe(false);
      expect(res.hasLower).toBe(false);
      expect(res.errors).toContain('Al menos una letra minúscula');
    });

    it('rechaza contraseñas sin número (paridad con ContrasenaValida!)', () => {
      const res = validatePasswordPolicy('ContrasenaValida!');
      expect(res.valid).toBe(false);
      expect(res.hasDigit).toBe(false);
      expect(res.errors).toContain('Al menos un número');
    });

    it('rechaza contraseñas sin símbolo o puntuación (paridad con ContrasenaValida12)', () => {
      const res = validatePasswordPolicy('ContrasenaValida12');
      expect(res.valid).toBe(false);
      expect(res.hasSymbol).toBe(false);
      expect(res.errors).toContain('Al menos un símbolo (ej. !@#$%^&*)');
    });

    it('acepta contraseñas válidas que cumplen exactamente la política (paridad con Valida2026!A y ContraseñaMuySegura2026#)', () => {
      const exact12 = validatePasswordPolicy('Valida2026!A');
      expect(exact12.valid).toBe(true);
      expect(exact12.hasMinLength).toBe(true);
      expect(exact12.hasUpper).toBe(true);
      expect(exact12.hasLower).toBe(true);
      expect(exact12.hasDigit).toBe(true);
      expect(exact12.hasSymbol).toBe(true);
      expect(exact12.errors.length).toBe(0);

      const longPass = validatePasswordPolicy('ContraseñaMuySegura2026#');
      expect(longPass.valid).toBe(true);
      expect(longPass.errors.length).toBe(0);
    });
  });
});
