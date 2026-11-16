package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
)

type Argon2Params struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

var DefaultArgon2Params = Argon2Params{
	Memory:      64 * 1024, // 64 MB
	Iterations:  1,
	Parallelism: 4,
	SaltLength:  16,
	KeyLength:   32,
}

// argon2Semaphore limita la concurrencia a maximo 2 operaciones simultaneas de Argon2id
// garantizando un pico maximo de memoria de 128 MB (2 x 64 MB), protegiendo el VPS.
var argon2Semaphore = make(chan struct{}, 2)

// dummyHash se genera al inicializar el paquete para verificaciones de tiempo constante
// cuando un correo electronico no existe, previniendo enumeracion de usuarios.
var dummyHash string

func init() {
	var err error
	dummyHash, err = HashPassword("dummy-timing-password-prevent-enumeration-2026")
	if err != nil {
		panic(fmt.Sprintf("error fatal generando dummyHash de argon2id: %v", err))
	}
}

func HashPassword(password string) (string, error) {
	argon2Semaphore <- struct{}{}
	defer func() { <-argon2Semaphore }()

	salt := make([]byte, DefaultArgon2Params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("error generando salt: %w", err)
	}

	hash := argon2.IDKey(
		[]byte(password),
		salt,
		DefaultArgon2Params.Iterations,
		DefaultArgon2Params.Memory,
		DefaultArgon2Params.Parallelism,
		DefaultArgon2Params.KeyLength,
	)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	encoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		DefaultArgon2Params.Memory,
		DefaultArgon2Params.Iterations,
		DefaultArgon2Params.Parallelism,
		b64Salt,
		b64Hash,
	)

	return encoded, nil
}

func VerifyPassword(hashedPassword, password string) (bool, error) {
	argon2Semaphore <- struct{}{}
	defer func() { <-argon2Semaphore }()

	parts := strings.Split(hashedPassword, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("formato de hash incompatible")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("version incompatible de argon2")
	}

	var memory, iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, errors.New("parametros invalidos en hash")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("salt invalido")
	}

	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("hash invalido")
	}

	comparisonHash := argon2.IDKey(
		[]byte(password),
		salt,
		iterations,
		memory,
		parallelism,
		uint32(len(expectedHash)),
	)

	if subtle.ConstantTimeCompare(expectedHash, comparisonHash) == 1 {
		return true, nil
	}

	return false, nil
}

// VerifyPasswordOrDummy ejecuta la verificacion de contrasena o una verificacion ficticia
// contra dummyHash si el hash del usuario es nil o vacio. Siempre ejecuta el algoritmo
// para evitar ataques de temporizacion.
func VerifyPasswordOrDummy(passwordHash *string, password string) (bool, error) {
	if passwordHash == nil || *passwordHash == "" {
		_, _ = VerifyPassword(dummyHash, password)
		return false, nil
	}
	return VerifyPassword(*passwordHash, password)
}

// ValidatePasswordPolicy exige: mínimo 12 caracteres, al menos 1 letra mayúscula,
// 1 letra minúscula, 1 número y 1 símbolo/signo de puntuación.
func ValidatePasswordPolicy(password string) error {
	if len(password) < 12 {
		return errors.New("la contraseña debe tener al menos 12 caracteres")
	}

	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, ch := range password {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSymbol = true
		}
	}

	if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
		return errors.New("la contraseña debe contener al menos una mayúscula, una minúscula, un número y un símbolo")
	}

	return nil
}

// GenerateSecureTemporaryPassword genera una contraseña temporal de 14 caracteres
// utilizando crypto/rand, combinando mayúsculas, minúsculas, dígitos y símbolos.
// Cumple estrictamente con ValidatePasswordPolicy y no se escribe en logs.
func GenerateSecureTemporaryPassword() (string, error) {
	const (
		upper   = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		lower   = "abcdefghijkmnpqrstuvwxyz"
		digits  = "23456789"
		symbols = "!@#$%^&*()-_=+"
	)
	allChars := upper + lower + digits + symbols

	bytes := make([]byte, 14)
	b, err := cryptoRandInt(len(upper))
	if err != nil {
		return "", err
	}
	bytes[0] = upper[b]

	b, err = cryptoRandInt(len(lower))
	if err != nil {
		return "", err
	}
	bytes[1] = lower[b]

	b, err = cryptoRandInt(len(digits))
	if err != nil {
		return "", err
	}
	bytes[2] = digits[b]

	b, err = cryptoRandInt(len(symbols))
	if err != nil {
		return "", err
	}
	bytes[3] = symbols[b]

	for i := 4; i < 14; i++ {
		idx, err := cryptoRandInt(len(allChars))
		if err != nil {
			return "", err
		}
		bytes[i] = allChars[idx]
	}

	for i := len(bytes) - 1; i > 0; i-- {
		j, err := cryptoRandInt(i + 1)
		if err != nil {
			return "", err
		}
		bytes[i], bytes[j] = bytes[j], bytes[i]
	}

	res := string(bytes)
	if err := ValidatePasswordPolicy(res); err != nil {
		return "", err
	}
	return res, nil
}

func cryptoRandInt(max int) (int, error) {
	nBig, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, fmt.Errorf("error generando entero seguro con crypto/rand: %w", err)
	}
	return int(nBig.Int64()), nil
}
