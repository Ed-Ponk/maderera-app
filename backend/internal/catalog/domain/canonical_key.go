package domain

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"

	apperrors "maderera/backend/platform/errors"
)

var whitespaceRegex = regexp.MustCompile(`\s+`)

// NormalizeText limpia espacios en blanco múltiples, extremos y convierte a minúsculas respetando UTF-8 (ñ, tildes).
func NormalizeText(s string) string {
	trimmed := strings.TrimSpace(s)
	collapsed := whitespaceRegex.ReplaceAllString(trimmed, " ")
	return strings.ToLower(collapsed)
}

// ParseNumberToRat convierte cualquier representación numérica soportada a un *big.Rat estrictamente positivo.
func ParseNumberToRat(val any) (*big.Rat, error) {
	var r *big.Rat
	switch v := val.(type) {
	case string:
		clean := strings.TrimSpace(v)
		if clean == "" {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "valor numérico vacío")
		}
		var ok bool
		r = new(big.Rat)
		if _, ok = r.SetString(clean); !ok {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("formato numérico inválido: %s", v))
		}
	case float64:
		clean := strconv.FormatFloat(v, 'f', -1, 64)
		var ok bool
		r = new(big.Rat)
		if _, ok = r.SetString(clean); !ok {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("número inválido: %v", v))
		}
	case int:
		r = big.NewRat(int64(v), 1)
	case int64:
		r = big.NewRat(v, 1)
	default:
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("tipo numérico no soportado: %T", val))
	}

	zero := new(big.Rat)
	if r.Cmp(zero) <= 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "las medidas deben ser mayores a cero")
	}
	return r, nil
}

// FormatCanonicalNumber devuelve el string canónico sin ceros redundantes.
func FormatCanonicalNumber(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	str := r.FloatString(6)
	str = strings.TrimRight(str, "0")
	str = strings.TrimRight(str, ".")
	return str
}

// NormalizeNumber convierte cualquier representación numérica a un string canónico sin ceros redundantes.
func NormalizeNumber(val any) (string, error) {
	r, err := ParseNumberToRat(val)
	if err != nil {
		return "", err
	}
	return FormatCanonicalNumber(r), nil
}

// BuildCanonicalKey valida atributos contra sus definiciones y produce la clave JSON canónica determinista.
func BuildCanonicalKey(attributes map[string]any, definitions []AttributeDefinition) (string, map[string]any, error) {
	if attributes == nil {
		attributes = make(map[string]any)
	}

	normalized := make(map[string]any)
	canonicalMap := make(map[string]string)

	for _, def := range definitions {
		rawVal, exists := attributes[def.AttributeCode]
		if !exists || rawVal == nil || fmt.Sprintf("%v", rawVal) == "" {
			if def.IsRequired {
				return "", nil, apperrors.NewWithMessage(
					apperrors.CodeInvalidInput,
					fmt.Sprintf("el atributo obligatorio '%s' (%s) no fue proporcionado", def.Name, def.AttributeCode),
				)
			}
			continue
		}

		switch def.DataType {
		case DataTypeText:
			sVal := fmt.Sprintf("%v", rawVal)
			norm := NormalizeText(sVal)
			if def.IsRequired && norm == "" {
				return "", nil, apperrors.NewWithMessage(
					apperrors.CodeInvalidInput,
					fmt.Sprintf("el atributo '%s' no puede estar en blanco", def.Name),
				)
			}
			if norm != "" {
				normalized[def.AttributeCode] = norm
				canonicalMap[def.AttributeCode] = norm
			}

		case DataTypeNumber:
			r, err := ParseNumberToRat(rawVal)
			if err != nil {
				return "", nil, apperrors.NewWithMessage(
					apperrors.CodeInvalidInput,
					fmt.Sprintf("atributo '%s': %s", def.Name, err.Error()),
				)
			}

			// Conversión de unidad de captura a unidad canónica si difieren (ej. 50.8 mm -> 2 in)
			if def.Unit != nil && def.CanonicalUnit != nil && *def.Unit != "" && *def.CanonicalUnit != "" && *def.Unit != *def.CanonicalUnit {
				converted, err := ConvertUnit(r, *def.Unit, *def.CanonicalUnit)
				if err != nil {
					return "", nil, apperrors.NewWithMessage(
						apperrors.CodeInvalidInput,
						fmt.Sprintf("atributo '%s': error convirtiendo de %s a %s: %s", def.Name, *def.Unit, *def.CanonicalUnit, err.Error()),
					)
				}
				r = converted
			}

			numStr := FormatCanonicalNumber(r)
			normalized[def.AttributeCode] = numStr
			canonicalMap[def.AttributeCode] = numStr

		case DataTypeEnum:
			sVal := fmt.Sprintf("%v", rawVal)
			norm := NormalizeText(sVal)

			var options []string
			if len(def.Options) > 0 {
				if err := json.Unmarshal(def.Options, &options); err != nil {
					return "", nil, apperrors.NewWithMessage(apperrors.CodeInternalError, "error al deserializar opciones de enum")
				}
			}

			found := false
			for _, opt := range options {
				if NormalizeText(opt) == norm {
					found = true
					norm = NormalizeText(opt)
					break
				}
			}

			if !found {
				return "", nil, apperrors.NewWithMessage(
					apperrors.CodeInvalidInput,
					fmt.Sprintf("el valor '%s' no es válido para el enum '%s' (opciones: %v)", sVal, def.Name, options),
				)
			}

			normalized[def.AttributeCode] = norm
			canonicalMap[def.AttributeCode] = norm

		default:
			return "", nil, apperrors.NewWithMessage(
				apperrors.CodeInvalidInput,
				fmt.Sprintf("tipo de dato desconocido '%s' para atributo '%s'", def.DataType, def.AttributeCode),
			)
		}
	}

	// Ordenar claves alfabéticamente para construir JSON canónico determinista
	keys := make([]string, 0, len(canonicalMap))
	for k := range canonicalMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	canonicalBytes, err := json.Marshal(canonicalMap)
	if err != nil {
		return "", nil, apperrors.NewWithMessage(apperrors.CodeInternalError, "error serializando clave canónica")
	}

	return string(canonicalBytes), normalized, nil
}
