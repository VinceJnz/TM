package viewHelpers

import (
	"encoding/json"
	"strings"
	"syscall/js"

	"client1/v2/app/api"
)

func questionControl(doc, parent js.Value, label, tag string) js.Value {
	wrapper := doc.Call("createElement", "label")
	wrapper.Set("className", "tm-participant-field")
	input := doc.Call("createElement", tag)
	wrapper.Call("append", label, input)
	parent.Call("appendChild", wrapper)
	return input
}

func questionOption(doc js.Value, value, label string) js.Value {
	option := doc.Call("createElement", "option")
	option.Set("value", value)
	option.Set("textContent", label)
	return option
}

func QuestionField(doc, form js.Value, question api.Question, previous json.RawMessage) func() any {
	if question.Type == "multiple_choice" {
		label := question.Label
		if question.Required {
			label += " (select at least one)"
		}
		field := questionControl(doc, form, label, "select")
		field.Set("multiple", true)
		field.Set("required", question.Required)
		var values []string
		_ = json.Unmarshal(previous, &values)
		for _, value := range question.Options {
			option := questionOption(doc, value, value)
			field.Call("appendChild", option)
			for _, selected := range values {
				if selected == value {
					option.Set("selected", true)
				}
			}
		}
		return func() any {
			selected := field.Get("selectedOptions")
			if selected.Length() == 0 {
				return nil
			}
			values := make([]string, selected.Length())
			for index := range values {
				values[index] = selected.Index(index).Get("value").String()
			}
			return values
		}
	}
	if question.Type == "text" {
		field := questionControl(doc, form, question.Label, "textarea")
		field.Set("required", question.Required)
		field.Set("maxLength", 4000)
		var value string
		_ = json.Unmarshal(previous, &value)
		field.Set("value", value)
		return func() any {
			if text := strings.TrimSpace(field.Get("value").String()); text != "" {
				return text
			}
			return nil
		}
	}
	field := questionControl(doc, form, question.Label, "select")
	field.Set("required", question.Required)
	field.Call("appendChild", questionOption(doc, "", "Select an answer"))
	if question.Type == "yes_no" {
		field.Call("appendChild", questionOption(doc, "yes", "Yes"))
		field.Call("appendChild", questionOption(doc, "no", "No"))
		if string(previous) == "true" {
			field.Set("value", "yes")
		} else if string(previous) == "false" {
			field.Set("value", "no")
		}
		return func() any {
			if value := field.Get("value").String(); value != "" {
				return value == "yes"
			}
			return nil
		}
	}
	var previousValue string
	_ = json.Unmarshal(previous, &previousValue)
	for _, value := range question.Options {
		field.Call("appendChild", questionOption(doc, value, value))
	}
	field.Set("value", previousValue)
	return func() any {
		if selected := field.Get("value").String(); selected != "" {
			return selected
		}
		return nil
	}
}
