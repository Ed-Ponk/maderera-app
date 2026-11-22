package domain_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"maderera/backend/internal/imports/domain"
)

func TestGenerateTemplate(t *testing.T) {
	tmplBytes, err := domain.GenerateTemplate()
	if err != nil {
		t.Fatalf("GenerateTemplate fallo: %v", err)
	}
	if len(tmplBytes) == 0 {
		t.Fatalf("el template generado esta vacio")
	}

	f, err := excelize.OpenReader(bytes.NewReader(tmplBytes))
	if err != nil {
		t.Fatalf("no se pudo abrir el archivo de plantilla generado con excelize: %v", err)
	}
	defer f.Close()

	rows, err := f.GetRows("Apertura")
	if err != nil {
		t.Fatalf("error leyendo hoja 'Apertura': %v", err)
	}

	if len(rows) < 2 {
		t.Fatalf("se esperaban al menos 2 filas (cabecera + ejemplo), se obtuvieron %d", len(rows))
	}

	expectedHeaders := []string{
		"tipo_producto", "codigo_producto", "especie", "espesor", "ancho", "largo", "espesor_mm", "cantidad", "costo_unitario",
	}
	headerRow := rows[0]
	for i, exp := range expectedHeaders {
		if i >= len(headerRow) || !strings.EqualFold(strings.TrimSpace(headerRow[i]), exp) {
			t.Errorf("cabecera [%d] esperada '%s', obtenida '%v'", i, exp, headerRow)
		}
	}
}

func TestParseFile_CSV(t *testing.T) {
	csvData := `tipo_producto,especie,calidad,espesor_pulg,ancho_pulg,largo_pies,espesor_mm,ancho_m,largo_m,cantidad,costo_unitario
tablon,tornillo,primera,2,4,10,,,,15,12.50
triplay,,,,"",,"18",1.22,2.44,30,
`
	rows, err := domain.ParseFile("apertura.csv", bytes.NewReader([]byte(csvData)))
	if err != nil {
		t.Fatalf("ParseFile CSV fallo: %v", err)
	}

	if len(rows) != 2 {
		t.Fatalf("se esperaban 2 filas parseadas, se obtuvieron %d", len(rows))
	}

	// Fila 1: Tablón
	row1 := rows[0]
	if row1.RowNumber != 2 {
		t.Errorf("RowNumber esperado 2, obtenido %d", row1.RowNumber)
	}
	if row1.ProductType != "tablon" {
		t.Errorf("ProductType esperado 'tablon', obtenido '%s'", row1.ProductType)
	}
	if row1.Quantity != 15 {
		t.Errorf("Quantity esperado 15, obtenido %d", row1.Quantity)
	}
	if row1.UnitCost == nil || *row1.UnitCost != "12.5000" {
		t.Errorf("UnitCost esperado '12.5000', obtenido %v", row1.UnitCost)
	}

	// Fila 2: Triplay
	row2 := rows[1]
	if row2.ProductType != "triplay" {
		t.Errorf("ProductType esperado 'triplay', obtenido '%s'", row2.ProductType)
	}
	if row2.Quantity != 30 {
		t.Errorf("Quantity esperado 30, obtenido %d", row2.Quantity)
	}
	if row2.UnitCost != nil {
		t.Errorf("UnitCost esperado nil para fila sin costo, obtenido %v", *row2.UnitCost)
	}
}

func TestParseFile_InvalidExcel(t *testing.T) {
	_, err := domain.ParseFile("archivo.xlsx", bytes.NewReader([]byte("contenido no valido")))
	if err == nil {
		t.Fatalf("se esperaba error para excel invalido")
	}
}
