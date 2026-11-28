package tripView

import (
	"client1/v2/app/api"
	"client1/v2/app/domEvents"
	"client1/v2/views/utils/viewHelpers"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"syscall/js"
)

func (e *ItemEditor) openQuestionnaire(trip TableData) {
	e.editLoad.Cancel()
	viewHelpers.Pending(e.Div, false)
	ticket := e.questionLoad.Start()
	e.EditDiv.Set("textContent", "Loading questionnaires…")
	e.EditDiv.Get("style").Set("display", "block")
	path := ApiURL + "/" + strconv.Itoa(trip.ID) + "/questionnaire"
	go func() {
		var selected api.Questionnaire
		var choices []api.PublishedQuestionnaire
		err := e.client.RequestContext(ticket.Context, http.MethodGet, path, &selected, nil)
		if err == nil {
			err = e.client.RequestContext(ticket.Context, http.MethodGet, ApiURL+"/questionnaire-choices", &choices, nil)
		}
		if !ticket.Finish(err) {
			return
		}
		e.EditDiv.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(e.EditDiv, func() { e.openQuestionnaire(trip) })
			return
		}
		e.renderQuestionnaireAssignment(trip, path, selected.Revision, choices)
	}()
}

func (e *ItemEditor) renderQuestionnaireAssignment(trip TableData, path string, selected int, choices []api.PublishedQuestionnaire) {
	form := e.document.Call("createElement", "form")
	form.Set("className", "tm-card")
	label := e.document.Call("createElement", "label")
	selectBox := e.document.Call("createElement", "select")
	selectBox.Set("id", "trip-questionnaire-revision")
	label.Call("append", "Questionnaire for "+trip.Name, selectBox)
	appendOption := func(id int, name string) {
		option := e.document.Call("createElement", "option")
		option.Set("value", strconv.Itoa(id))
		option.Set("textContent", name)
		selectBox.Call("appendChild", option)
	}
	appendOption(0, "No questionnaire")
	sort.SliceStable(choices, func(i, j int) bool {
		left, right := strings.ToLower(choices[i].Name), strings.ToLower(choices[j].Name)
		if left != right {
			return left < right
		}
		return choices[i].Version > choices[j].Version
	})
	found := selected == 0
	for _, choice := range choices {
		appendOption(choice.ID, choice.Label())
		found = found || selected == choice.ID
	}
	if !found {
		appendOption(selected, "Currently assigned version (retired)")
	}
	selectBox.Set("value", strconv.Itoa(selected))
	save := viewHelpers.SubmitButton(e.document, "Save questionnaire", "")
	viewHelpers.StyleButtonPrimary(save)
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		e.questionLoad.Cancel()
		e.rowEditor.Close(true)
		return nil
	}, e.document, "Cancel", "")
	form.Call("append", label, save, cancel)
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		revision, err := strconv.Atoi(selectBox.Get("value").String())
		if err != nil {
			return nil
		}
		ticket := e.questionLoad.Start()
		viewHelpers.Pending(form, true)
		go func() {
			input := map[string]int{"previous_revision_id": selected, "revision_id": revision}
			err := e.client.RequestContext(ticket.Context, http.MethodPut, path, nil, input)
			if !ticket.Finish(err) {
				return
			}
			viewHelpers.Pending(form, false)
			if err != nil {
				e.onCompletionMsg("The questionnaire could not be assigned. Reopen the selector to check the current assignment and available versions.")
				return
			}
			e.rowEditor.Close(true)
			e.onCompletionMsg("Questionnaire assignment saved.")
		}()
		return nil
	})
	e.EditDiv.Call("appendChild", form)
	e.rowEditor.Focus()
}
