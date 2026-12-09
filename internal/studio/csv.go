package studio

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type CSVColumns struct {
	SKU      string `json:"sku,omitempty"`
	Name     string `json:"name,omitempty"`
	Quantity string `json:"quantity,omitempty"`
	Install  string `json:"install,omitempty"`
	Spare    string `json:"spare,omitempty"`
}

type CSVInput struct {
	Text      string     `json:"text"`
	Columns   CSVColumns `json:"columns,omitempty"`
	Delimiter string     `json:"delimiter,omitempty"`
}

func ParseCSV(input CSVInput) ([]Part, error) {
	if len(input.Text) > MaxAssetBytes {
		return nil, errors.New("CSV exceeds size limit")
	}
	source := strings.TrimPrefix(input.Text, "\ufeff")
	reader := csv.NewReader(strings.NewReader(source))
	delimiter, err := csvDelimiter(source, input.Delimiter)
	if err != nil {
		return nil, err
	}
	reader.Comma = delimiter
	reader.TrimLeadingSpace = true
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("CSV header: %w", err)
	}
	for i, header := range headers {
		headers[i] = strings.ToLower(strings.TrimSpace(header))
	}
	mapping := input.Columns
	sku := column(headers, mapping.SKU, "sku", "article", "part", "part number", "артикул", "код", "деталь")
	name := column(headers, mapping.Name, "name", "title", "description", "название", "наименование", "описание")
	quantity := column(headers, mapping.Quantity, "quantity", "qty", "count", "количество", "кол-во", "шт")
	install := column(headers, mapping.Install, "install", "installed", "установка", "монтаж")
	spare := column(headers, mapping.Spare, "spare", "spares", "запас", "резерв")
	if sku < 0 || name < 0 || quantity < 0 || (mapping.Install != "" && install < 0) || (mapping.Spare != "" && spare < 0) {
		return nil, errors.New("CSV row 1: map sku, name and quantity to distinct column names")
	}
	used := map[int]bool{}
	for _, index := range []int{sku, name, quantity, install, spare} {
		if index >= 0 && used[index] {
			return nil, errors.New("CSV row 1: column mappings must be distinct")
		}
		used[index] = index >= 0
	}
	result := []Part{}
	seen := map[string]bool{}
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return nil, fmt.Errorf("CSV: %w", err)
		}
		row, _ := reader.FieldPos(0)
		if len(result) >= maxItems {
			return nil, fmt.Errorf("CSV row %d: too many items", row)
		}
		part := Part{SKU: strings.TrimSpace(fields[sku]), Name: strings.TrimSpace(fields[name])}
		part.Quantity, err = strconv.Atoi(strings.TrimSpace(fields[quantity]))
		if err != nil {
			return nil, fmt.Errorf("CSV row %d: quantity must be an integer", row)
		}
		part.Install, err = optionalQuantity(fields, install)
		if err != nil {
			return nil, fmt.Errorf("CSV row %d: install must be an integer", row)
		}
		part.Spare, err = optionalQuantity(fields, spare)
		if err != nil {
			return nil, fmt.Errorf("CSV row %d: spare must be an integer", row)
		}
		if err := validatePart(part); err != nil {
			return nil, fmt.Errorf("CSV row %d: %w", row, err)
		}
		if seen[part.SKU] {
			return nil, fmt.Errorf("CSV row %d: duplicate sku %q", row, part.SKU)
		}
		seen[part.SKU] = true
		result = append(result, part)
	}
}

func csvDelimiter(source, requested string) (rune, error) {
	if requested != "" {
		if requested == "," || requested == ";" || requested == "\t" {
			return rune(requested[0]), nil
		}
		return 0, errors.New("CSV delimiter must be comma, semicolon or tab")
	}
	selected, columns := ',', 0
	for _, delimiter := range []rune{',', ';', '\t'} {
		reader := csv.NewReader(strings.NewReader(source))
		reader.Comma = delimiter
		reader.TrimLeadingSpace = true
		fields, err := reader.Read()
		if err == nil && len(fields) > columns {
			selected, columns = delimiter, len(fields)
		}
	}
	return selected, nil
}

func column(headers []string, name string, aliases ...string) int {
	if name != "" {
		aliases = []string{strings.ToLower(strings.TrimSpace(name))}
	}
	for _, alias := range aliases {
		index := -1
		for i, header := range headers {
			if header != alias {
				continue
			}
			if index >= 0 {
				return -1
			}
			index = i
		}
		if index >= 0 {
			return index
		}
	}
	return -1
}

func optionalQuantity(fields []string, index int) (*int, error) {
	if index < 0 || strings.TrimSpace(fields[index]) == "" {
		return nil, nil
	}
	number, err := strconv.Atoi(strings.TrimSpace(fields[index]))
	return &number, err
}
