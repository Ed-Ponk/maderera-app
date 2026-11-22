package domain

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type ParsedRow struct {
	RowNumber   int
	RawData     map[string]any
	ProductType string
	SKU         string
	Attributes  map[string]any
	Quantity    int
	UnitCost    *string
	SyntaxError string
}

func ParseFile(filename string, reader io.Reader) ([]ParsedRow, error) {
	lower := strings.ToLower(filename)
	if strings.HasSuffix(lower, ".csv") {
		return parseCSV(reader)
	}
	return parseXLSX(reader)
}

func parseXLSX(reader io.Reader) ([]ParsedRow, error) {
	f, err := excelize.OpenReader(reader)
	if err != nil {
		return nil, fmt.Errorf("archivo excel inválido o dañado: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("el archivo excel no contiene hojas")
	}

	sheetName := sheets[0]
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, fmt.Errorf("error leyendo hoja %s: %w", sheetName, err)
	}

	return processMatrix(rows)
}

func parseCSV(reader io.Reader) ([]ParsedRow, error) {
	r := csv.NewReader(reader)
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("error leyendo archivo csv: %w", err)
	}
	return processMatrix(rows)
}

func processMatrix(rows [][]string) ([]ParsedRow, error) {
	if len(rows) < 2 {
		return nil, fmt.Errorf("el archivo debe contener al menos la cabecera y una fila de datos")
	}

	// Normalizar cabeceras de la fila 0
	headerMap := make(map[string]int)
	for colIdx, colName := range rows[0] {
		cleanName := strings.ToLower(strings.TrimSpace(colName))
		cleanName = strings.ReplaceAll(cleanName, " ", "_")
		headerMap[cleanName] = colIdx
	}

	// Verificar columnas mínimas requeridas
	if _, ok := headerMap["cantidad"]; !ok {
		return nil, fmt.Errorf("columna requerida 'cantidad' no encontrada en la cabecera")
	}

	var parsedRows []ParsedRow

	for rowIdx := 1; rowIdx < len(rows); rowIdx++ {
		row := rows[rowIdx]
		if len(row) == 0 || isRowEmpty(row) {
			continue // omitir filas vacías
		}

		pRow := ParsedRow{
			RowNumber:  rowIdx + 1, // index base 1 para el usuario
			RawData:    make(map[string]any),
			Attributes: make(map[string]any),
		}

		getVal := func(header string) string {
			if idx, ok := headerMap[header]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
			return ""
		}

		for h, idx := range headerMap {
			if idx < len(row) {
				pRow.RawData[h] = row[idx]
			}
		}

		pRow.ProductType = getVal("tipo_producto")
		pRow.SKU = getVal("codigo_producto")
		if pRow.SKU == "" {
			pRow.SKU = getVal("sku")
		}

		// Atributos de tablón / madera
		if esp := getVal("especie"); esp != "" {
			pRow.Attributes["especie"] = strings.ToLower(esp)
		}
		if t := getVal("tipo"); t != "" {
			pRow.Attributes["tipo"] = strings.ToLower(t)
		}
		if espesor := getVal("espesor"); espesor != "" {
			if num, err := strconv.ParseFloat(espesor, 64); err == nil {
				pRow.Attributes["espesor"] = num
			} else {
				pRow.SyntaxError = fmt.Sprintf("El atributo 'espesor' debe ser numérico (recibido: '%s')", espesor)
			}
		}
		if ancho := getVal("ancho"); ancho != "" {
			if num, err := strconv.ParseFloat(ancho, 64); err == nil {
				pRow.Attributes["ancho"] = num
			} else {
				pRow.SyntaxError = fmt.Sprintf("El atributo 'ancho' debe ser numérico (recibido: '%s')", ancho)
			}
		}
		if largo := getVal("largo"); largo != "" {
			if num, err := strconv.ParseFloat(largo, 64); err == nil {
				pRow.Attributes["largo"] = num
			} else {
				pRow.SyntaxError = fmt.Sprintf("El atributo 'largo' debe ser numérico (recibido: '%s')", largo)
			}
		}
		if espMM := getVal("espesor_mm"); espMM != "" {
			if num, err := strconv.ParseFloat(espMM, 64); err == nil {
				pRow.Attributes["espesor_mm"] = num
			} else {
				pRow.SyntaxError = fmt.Sprintf("El atributo 'espesor_mm' debe ser numérico (recibido: '%s')", espMM)
			}
		}

		// Cantidad
		qtyStr := getVal("cantidad")
		if qtyStr == "" {
			pRow.SyntaxError = "La columna 'cantidad' es obligatoria y no puede estar vacía"
		} else {
			q, err := strconv.Atoi(qtyStr)
			if err != nil || q <= 0 {
				pRow.SyntaxError = fmt.Sprintf("La cantidad debe ser un entero positivo mayor a cero (recibido: '%s')", qtyStr)
			} else {
				pRow.Quantity = q
			}
		}

		// Costo Unitario (Opcional)
		costStr := getVal("costo_unitario")
		if costStr == "" {
			costStr = getVal("costo")
		}
		if costStr != "" {
			// Normalizar coma a punto
			costStr = strings.ReplaceAll(costStr, ",", ".")
			if c, err := strconv.ParseFloat(costStr, 64); err != nil || c < 0 {
				pRow.SyntaxError = fmt.Sprintf("El costo unitario debe ser un valor numérico mayor o igual a cero (recibido: '%s')", costStr)
			} else {
				cleanCost := fmt.Sprintf("%.4f", c)
				pRow.UnitCost = &cleanCost
			}
		}

		parsedRows = append(parsedRows, pRow)
	}

	return parsedRows, nil
}

func isRowEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func GenerateTemplate() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Apertura"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"tipo_producto",
		"codigo_producto",
		"especie",
		"espesor",
		"ancho",
		"largo",
		"espesor_mm",
		"cantidad",
		"costo_unitario",
	}

	for colIdx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}

	// Filas de ejemplo instructivas
	examples := [][]any{
		{"tablon", "", "tornillo", 2, 8, 10, "", 50, "8.5000"},
		{"tablon", "", "cedro", 2, 6, 12, "", 30, "11.2000"},
		{"triplay", "TRIP-18-4X8", "fenolico", "", 1.22, 2.44, 18, 25, ""}, // Sin costo
	}

	for rowIdx, ex := range examples {
		for colIdx, val := range ex {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			_ = f.SetCellValue(sheet, cell, val)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
