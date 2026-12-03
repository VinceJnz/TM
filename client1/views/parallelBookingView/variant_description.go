package parallelBookingView

import (
	"client1/v2/app/domEvents"
	"strconv"
	"strings"
	"syscall/js"
)

const descriptionSeparator = " · "

type descriptionChoices struct {
	Source string            `json:"source"`
	Values map[string]string `json:"values"`
	Extra  string            `json:"extra,omitempty"`
}

type descriptionOption struct{ value, label string }

type descriptionGroup struct {
	key, label string
	options    []descriptionOption
	field      js.Value
}

func (v *View) variantDescriptionBuilder(form, description js.Value, choices inventoryChoices, units []string, saved **descriptionChoices) {
	groups := []descriptionGroup{{key: "season", label: "Season"}, {key: "membership", label: "Membership"}, {key: "age", label: "Age range"}, {key: "coverage", label: "Coverage"}}
	groups[1].options = []descriptionOption{{"members-only", "Members only"}}
	for index, items := range [][]inventoryChoice{choices.Seasons, choices.Memberships, choices.AgeGroups} {
		for _, item := range items {
			groups[index].options = append(groups[index].options, descriptionOption{strconv.Itoa(item.ID), item.Name})
		}
	}
	for _, unit := range units {
		groups[3].options = append(groups[3].options, descriptionOption{unit, "Per " + unit})
	}
	details := v.element(form, "details", "")
	v.disclosureHeading(details, "Build description")
	fields := v.element(details, "div", "")
	fields.Set("className", "tm-booking-fields")
	for index := range groups {
		group := &groups[index]
		group.field = v.element(v.element(fields, "label", group.label+" "), "select", "")
		v.element(group.field, "option", "Skip").Set("value", "")
		for _, option := range group.options {
			v.element(group.field, "option", option.label).Set("value", option.value)
		}
	}
	extra := v.element(v.element(fields, "label", "Additional wording "), "input", "")
	extra.Set("maxLength", 200)
	hydrated := false
	var current string
	domEvents.Listen(details, "toggle", func(_ js.Value, _ []js.Value) any {
		text := strings.TrimSpace(description.Get("value").String())
		if !details.Get("open").Bool() || (hydrated && text == current) {
			return nil
		}
		current, hydrated = text, true
		selection := restoreDescription(text, groups, *saved)
		for _, group := range groups {
			group.field.Set("value", selection.Values[group.key])
		}
		extra.Set("value", selection.Extra)
		return nil
	})
	v.button(details, "Use description", func(_ js.Value) {
		selection := &descriptionChoices{Values: map[string]string{}, Extra: strings.TrimSpace(extra.Get("value").String())}
		var parts []string
		for _, group := range groups {
			value := group.field.Get("value").String()
			for _, option := range group.options {
				if value == option.value {
					selection.Values[group.key] = value
					parts = append(parts, option.label)
					break
				}
			}
		}
		if selection.Extra != "" {
			parts = append(parts, selection.Extra)
		}
		selection.Source = strings.Join(parts, descriptionSeparator)
		if len([]rune(selection.Source)) > 200 {
			v.status.Set("textContent", "Choose a shorter description.")
			return
		}
		*saved, current = selection, selection.Source
		description.Set("value", selection.Source)
		description.Call("dispatchEvent", js.Global().Get("Event").New("input", map[string]any{"bubbles": true}))
		description.Call("focus")
	})
}

func restoreDescription(text string, groups []descriptionGroup, saved *descriptionChoices) descriptionChoices {
	if saved != nil && saved.Source == text {
		valid := true
		for _, group := range groups {
			if value := saved.Values[group.key]; value != "" {
				found := false
				for _, option := range group.options {
					found = found || value == option.value
				}
				valid = valid && found
			}
		}
		if valid {
			return *saved
		}
	}
	result := descriptionChoices{Values: map[string]string{}}
	var extra []string
	for _, part := range strings.Split(text, descriptionSeparator) {
		key, value, matches := "", "", 0
		for _, group := range groups {
			for _, option := range group.options {
				if strings.EqualFold(strings.TrimSpace(part), option.label) {
					key, value, matches = group.key, option.value, matches+1
				}
			}
		}
		if matches == 1 && result.Values[key] == "" {
			result.Values[key] = value
		} else if part != "" {
			extra = append(extra, part)
		}
	}
	result.Extra = strings.Join(extra, descriptionSeparator)
	return result
}
