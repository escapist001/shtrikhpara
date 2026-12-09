package studio

import (
	"fmt"
	"slices"
	"strings"
)

func Compare(input CompareInput) (Report, error) {
	before, after, err := selectedRevisions(input)
	if err != nil {
		return Report{}, err
	}
	report := Report{
		From: before.ID, To: after.ID, Version: input.Project.Version,
		Issues: []Issue{}, Changes: changes(before.BOM, after.BOM),
	}
	checks := review{
		report: &report, decisions: input.Project.Decisions,
		parts: partsBySKU(after.BOM), occurrences: byID(after.Occurrences, func(item Occurrence) string { return item.ID }),
		assets:    byID(after.Assets, func(item Asset) string { return item.ID }),
		oldAssets: byID(before.Assets, func(item Asset) string { return item.ID }),
		oldSteps:  byID(before.Steps, func(item Step) string { return item.ID }),
		installed: map[string]int{}, countSteps: map[string]int{}, stepOrder: map[string]int{},
		firstStep: map[string]string{}, unlinked: map[string][]string{},
	}
	linked := map[string]bool{}
	for i, step := range after.Steps {
		checks.stepOrder[step.ID] = i
		if step.SKU == "" {
			continue
		}
		if checks.countSteps[step.SKU] == 0 {
			checks.firstStep[step.SKU] = step.ID
		}
		checks.countSteps[step.SKU]++
		for _, id := range step.Occurrences {
			if occurrence, exists := checks.occurrences[id]; exists && occurrence.SKU == step.SKU {
				linked[id] = true
			}
		}
	}
	for _, occurrence := range after.Occurrences {
		if occurrence.SKU == "" {
			continue
		}
		if _, exists := checks.parts[occurrence.SKU]; exists {
			if !occurrence.Spare {
				checks.installed[occurrence.SKU]++
				if !linked[occurrence.ID] {
					checks.unlinked[occurrence.SKU] = append(checks.unlinked[occurrence.SKU], occurrence.ID)
				}
			}
			continue
		}
		checks.add("unknown-sku", "Экземпляр ссылается на отсутствующую позицию", fmt.Sprintf("%s привязан к %s, которого нет в ведомости %s.", occurrence.ID, occurrence.SKU, after.ID), Issue{SKU: occurrence.SKU, Occurrence: occurrence.ID}, occurrence, false)
	}
	for _, part := range after.BOM {
		checks.allocation(part)
	}
	oldParts := partsBySKU(before.BOM)
	for _, change := range report.Changes {
		part, exists := checks.parts[change.SKU]
		if !exists || (change.Kind != "added" && change.Kind != "quantity") || installedQuantity(part) <= 0 {
			continue
		}
		key := Issue{SKU: change.SKU}
		if checks.installed[change.SKU] == 0 && (change.Kind == "added" || oldParts[change.SKU].Quantity == 0) {
			checks.add("unbound-sku", "Позиция не привязана к сборке", fmt.Sprintf("У %s нет установленного экземпляра в %s. Добавьте связь с деталью и шагом.", change.SKU, after.ID), key, part, false)
		} else if checks.countSteps[change.SKU] == 0 {
			checks.add("missing-step", "Позиция не используется ни в одном шаге", fmt.Sprintf("Укажите %s в шаге, где деталь устанавливается.", change.SKU), key, part, false)
		}
	}
	for _, step := range after.Steps {
		checks.step(step)
	}
	slices.SortFunc(report.Issues, func(a, b Issue) int {
		return strings.Compare(a.Kind+"\x00"+a.SKU+"\x00"+a.Step+"\x00"+a.Occurrence+"\x00"+a.Asset, b.Kind+"\x00"+b.SKU+"\x00"+b.Step+"\x00"+b.Occurrence+"\x00"+b.Asset)
	})
	return report, nil
}

func selectedRevisions(input CompareInput) (Revision, Revision, error) {
	if err := input.Project.Validate(); err != nil {
		return Revision{}, Revision{}, err
	}
	before, beforeOK := input.Project.Revision(input.From)
	after, afterOK := input.Project.Revision(input.To)
	if !beforeOK || !afterOK || input.From == input.To {
		return Revision{}, Revision{}, fmt.Errorf("select two different revisions that exist in the project")
	}
	return before, after, nil
}

type review struct {
	report                           *Report
	decisions                        map[string]Decision
	parts                            map[string]Part
	occurrences                      map[string]Occurrence
	assets, oldAssets                map[string]Asset
	oldSteps                         map[string]Step
	installed, countSteps, stepOrder map[string]int
	firstStep                        map[string]string
	unlinked                         map[string][]string
}

func (r *review) add(kind, title, detail string, issue Issue, facts any, canDecide bool) {
	issue.ID = kind + "-" + fingerprint([]string{issue.SKU, issue.Step, issue.Occurrence, issue.Asset})[:20]
	if canDecide {
		issue.ID = kind + "-" + fingerprint([]string{issue.Step})[:20]
	}
	issue.Kind, issue.Title, issue.Detail = kind, title, detail
	issue.Fingerprint = fingerprint([]any{"studio-check/1", kind, facts})
	issue.CanDecide = canDecide
	if decision, exists := r.decisions[issue.ID]; canDecide && exists {
		issue.Resolved = decision.Fingerprint == issue.Fingerprint && strings.TrimSpace(decision.Note) != ""
		issue.Reopened = decision.Fingerprint != issue.Fingerprint
		if issue.Reopened {
			issue.Detail += " Основание изменилось после предыдущего решения."
		}
	}
	r.report.Issues = append(r.report.Issues, issue)
}

func (r *review) hadDecision(kind, step string) bool {
	_, exists := r.decisions[kind+"-"+fingerprint([]string{step})[:20]]
	return exists
}

func (r *review) allocation(part Part) {
	if part.Install == nil && part.Spare == nil {
		return
	}
	install := installedQuantity(part)
	spare := part.Quantity - install
	if part.Spare != nil {
		spare = *part.Spare
	}
	key := Issue{SKU: part.SKU}
	if install < 0 || spare < 0 || install+spare != part.Quantity {
		r.add("allocation", "Установка и запас не сходятся с ведомостью", fmt.Sprintf("%d на установку + %d в запас, а всего по ведомости %d.", install, spare, part.Quantity), key, part, false)
	}
	if actual := r.installed[part.SKU]; actual != install {
		r.add("occurrence-count", "Количество экземпляров не сходится с установкой", fmt.Sprintf("В сборке %d экземпляров %s, на установку указано %d.", actual, part.SKU, install), key, []any{install, actual}, false)
	}
	if install > 0 && r.countSteps[part.SKU] > 0 && len(r.unlinked[part.SKU]) > 0 {
		unlinked := sortedUnique(r.unlinked[part.SKU])
		link := Issue{SKU: part.SKU, Step: r.firstStep[part.SKU], Occurrence: unlinked[0]}
		r.add("unbound-sku", "Экземпляры не связаны с инструкцией", fmt.Sprintf("Добавьте в нужный шаг экземпляры %s.", strings.Join(unlinked, ", ")), link, unlinked, false)
	}

}

func (r *review) step(step Step) {
	key := Issue{SKU: step.SKU, Step: step.ID}
	part, hasPart := r.parts[step.SKU]
	if !hasPart && step.SKU != "" {
		r.add("unknown-sku", "Шаг ссылается на отсутствующую позицию", fmt.Sprintf("Артикул %s отсутствует в ведомости. Уточните позицию в шаге %s.", step.SKU, step.ID), key, step.SKU, false)
	}
	matching := r.stepOccurrences(step, key)
	if hasPart {
		expected := installedQuantity(part)
		if r.countSteps[step.SKU] > 1 && len(step.Occurrences) > 0 {
			expected = matching
		} else if actual := r.installed[step.SKU]; actual > 0 && (part.Install != nil || part.Spare != nil) {
			expected = actual
		}
		if expected != step.Quantity {
			r.add("manual-count", "Количество в шаге требует правки", fmt.Sprintf("В шаге указано %d, к установке %d.", step.Quantity, expected), key, []any{expected, step.Quantity, sortedUnique(step.Occurrences)}, false)
		}
	}
	for _, earlier := range sortedUnique(step.After) {
		order, exists := r.stepOrder[earlier]
		if !exists || order >= r.stepOrder[step.ID] {
			orderKey := key
			orderKey.Occurrence = earlier
			r.add("step-order", "Нарушена зависимость между шагами", fmt.Sprintf("Шаг %s должен следовать после %s.", step.ID, earlier), orderKey, []any{earlier, order, exists, r.stepOrder[step.ID]}, false)
		}
	}
	previous, known := r.oldSteps[step.ID]
	if known && hasPart && previous.SKU != "" && (previous.SKU != step.SKU || r.hadDecision("sku-changed", step.ID)) {
		r.add("sku-changed", "Проверьте назначение артикула", fmt.Sprintf("В исходном шаге указан %s, в проверяемом — %s. Сверьте деталь и узел.", previous.SKU, step.SKU), key, []any{step.ID, step.SKU, step.Configuration, sortedUnique(step.Occurrences)}, true)
	}
	r.stepAsset(step, previous, known, key)
}

func (r *review) stepOccurrences(step Step, key Issue) int {
	count := 0
	seen := map[string]bool{}
	for _, id := range step.Occurrences {
		key.Occurrence = id
		occurrence, exists := r.occurrences[id]
		switch {
		case seen[id]:
			r.add("duplicate-occurrence", "Экземпляр указан в шаге дважды", fmt.Sprintf("Оставьте одну ссылку на %s в шаге %s.", id, step.ID), key, id, false)
		case !exists:
			r.add("unknown-occurrence", "Шаг ссылается на неизвестный экземпляр", fmt.Sprintf("Экземпляр %s отсутствует в сборке.", id), key, id, false)
		case occurrence.Spare:
			r.add("spare-occurrence", "Шаг ссылается на запасной экземпляр", fmt.Sprintf("Экземпляр %s оформлен в запас.", id), key, occurrence, false)
		case step.SKU != "" && occurrence.SKU != step.SKU:
			r.add("occurrence-sku", "Артикул экземпляра расходится с шагом", fmt.Sprintf("Экземпляр %s привязан к %s, а шаг — к %s.", id, occurrence.SKU, step.SKU), key, occurrence, false)
		default:
			count++
		}
		seen[id] = true
		if exists && !compatible(occurrence.Configuration, step.Configuration) {
			r.add("occurrence-configuration", "Экземпляр неприменим к конфигурации шага", fmt.Sprintf("Экземпляр %s предназначен для %s, шаг — для %s.", id, occurrence.Configuration, step.Configuration), key, []string{occurrence.Configuration, step.Configuration}, false)
		}
	}
	return count
}

func (r *review) stepAsset(step, previous Step, known bool, key Issue) {
	key.Asset = step.Asset
	if step.Asset == "" {
		if known && previous.Asset != "" {
			r.add("asset-missing", "Из шага убран снимок", fmt.Sprintf("В исходном шаге был материал %s. Укажите подходящий материал для %s.", previous.Asset, step.ID), key, previous.Asset, false)
		}
		return
	}
	asset, exists := r.assets[step.Asset]
	if !exists {
		r.add("asset-missing", "Материал для шага не найден", fmt.Sprintf("Файл %s отсутствует в ревизии.", step.Asset), key, step.Asset, false)
		return
	}
	if !compatible(asset.Configuration, step.Configuration) {
		r.add("asset-configuration", "Материал неприменим к конфигурации шага", fmt.Sprintf("Файл %s относится к %s, шаг — к %s.", asset.Name, asset.Configuration, step.Configuration), key, []string{asset.Configuration, step.Configuration}, false)
		return
	}
	oldAsset := r.oldAssets[previous.Asset]
	if known && (step.Asset != previous.Asset || fingerprint(assetEvidence(step, asset)) != fingerprint(assetEvidence(previous, oldAsset)) || r.hadDecision("asset-changed", step.ID)) {
		oldName := oldAsset.Name
		if oldName == "" {
			oldName = "без снимка"
		}
		r.add("asset-changed", "Проверьте снимок и его применимость", fmt.Sprintf("Архивный материал: %s. Текущий: %s. Сверьте кадр в шаге %s.", oldName, asset.Name, step.ID), key, assetEvidence(step, asset), true)
	}
}

func assetEvidence(step Step, asset Asset) []any {
	return []any{step.ID, step.SKU, step.Configuration, sortedUnique(step.Occurrences), asset.ID, asset.Configuration, hash(asset.Data), asset.View}
}

func compatible(assetConfig, stepConfig string) bool {
	return assetConfig == "" || assetConfig == stepConfig
}

func installedQuantity(part Part) int {
	if part.Install != nil {
		return *part.Install
	}
	if part.Spare != nil {
		return part.Quantity - *part.Spare
	}
	return part.Quantity
}

func sortedUnique(values []string) []string {
	copyOfValues := append([]string{}, values...)
	slices.Sort(copyOfValues)
	return slices.Compact(copyOfValues)
}

func byID[T any](items []T, id func(T) string) map[string]T {
	result := make(map[string]T, len(items))
	for _, item := range items {
		result[id(item)] = item
	}
	return result
}

func partsBySKU(parts []Part) map[string]Part {
	return byID(parts, func(part Part) string { return part.SKU })
}

func changes(before, after []Part) []Change {
	old, current := partsBySKU(before), partsBySKU(after)
	result := []Change{}
	for _, part := range after {
		previous, exists := old[part.SKU]
		switch {
		case !exists:
			result = append(result, Change{SKU: part.SKU, Name: part.Name, After: part.Quantity, Kind: "added"})
		case previous.Quantity != part.Quantity:
			result = append(result, Change{SKU: part.SKU, Name: part.Name, Before: previous.Quantity, After: part.Quantity, Kind: "quantity"})
		}
	}
	for _, part := range before {
		if _, exists := current[part.SKU]; !exists {
			result = append(result, Change{SKU: part.SKU, Name: part.Name, Before: part.Quantity, Kind: "removed"})
		}
	}
	slices.SortFunc(result, func(a, b Change) int { return strings.Compare(a.SKU, b.SKU) })
	return result
}
