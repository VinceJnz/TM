package questionnaireView

import (
	"client1/v2/app/api"
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/utils/viewHelpers"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"syscall/js"
)

const ApiURL = "/questionnaires"
const TM2Resource = "tm2Questionnaires"

type Editor struct {
	document                      js.Value
	root, list, EditDiv, feedback js.Value
	client                        *httpProcessor.Client
	app                           *appCore.AppCore
	path                          string
	resource                      string
	questionLoad                  httpProcessor.LoadScope
	rowEditor                     viewHelpers.RowEditor
}

func New(document js.Value, app *appCore.AppCore) *Editor {
	return newEditor(document, app, ApiURL, "questionnaires")
}

func NewTM2(document js.Value, app *appCore.AppCore) *Editor {
	return newEditor(document, app, "/tm2/questionnaires", TM2Resource)
}

func newEditor(document js.Value, app *appCore.AppCore, path, resource string) *Editor {
	e := &Editor{document: document, client: app.HttpClient, app: app, path: path, resource: resource}
	e.root = document.Call("createElement", "section")
	return e
}

func (e *Editor) GetDiv() js.Value { return e.root }
func (e *Editor) Display()         { e.root.Set("hidden", false) }
func (e *Editor) Hide()            { e.root.Set("hidden", true); e.ResetView() }
func (e *Editor) ResetView() {
	e.questionLoad.Cancel()
	e.root.Set("textContent", "")
}

func (e *Editor) FetchItems() {
	e.ResetView()
	e.list = e.document.Call("createElement", "div")
	e.EditDiv = e.document.Call("createElement", "div")
	e.feedback = e.document.Call("createElement", "p")
	e.feedback.Call("setAttribute", "role", "status")
	e.root.Call("append", e.feedback, e.list)
	e.rowEditor.Mount(e.root, e.EditDiv)
	e.list.Set("textContent", "Loading questionnaires…")
	ticket := e.questionLoad.Start()
	go func() {
		var items []api.PublishedQuestionnaire
		err := e.client.RequestContext(ticket.Context, http.MethodGet, e.path, &items, nil)
		if !ticket.Finish(err) {
			return
		}
		e.list.Set("textContent", "")
		if err != nil {
			viewHelpers.RenderRetry(e.list, e.FetchItems)
			return
		}
		e.renderList(items)
	}()
}

func (e *Editor) renderList(items []api.PublishedQuestionnaire) {
	add := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
		if e.rowEditor.Open(js.Undefined(), trigger) {
			e.questionLoad.Cancel()
			e.renderQuestionnaire(api.PublishedQuestionnaire{}, api.Questionnaire{})
		}
		return nil
	}, e.document, "Add questionnaire", "")
	viewHelpers.Action(add, "POST")
	add.Set("hidden", !e.can("POST"))
	e.list.Call("appendChild", add)
	sort.Slice(items, func(i, j int) bool {
		left, right := strings.ToLower(items[i].Name), strings.ToLower(items[j].Name)
		if left != right {
			return left < right
		}
		if items[i].QuestionnaireID != items[j].QuestionnaireID {
			return items[i].QuestionnaireID < items[j].QuestionnaireID
		}
		return items[i].Version > items[j].Version
	})
	latest := make(map[int]bool)
	for _, item := range items {
		row := e.document.Call("createElement", "div")
		label := item.Label()
		if item.Retired {
			label += " (retired)"
		}
		row.Set("textContent", label)
		current := !latest[item.QuestionnaireID] && !item.Retired
		canEdit := current && e.can("PUT")
		latest[item.QuestionnaireID] = true
		caption := "View"
		if canEdit {
			caption = "Edit new version"
		}
		open := viewHelpers.Button(func(trigger js.Value, _ []js.Value) any {
			if e.rowEditor.Open(row, trigger) {
				e.openVersion(item, canEdit)
			}
			return nil
		}, e.document, caption, "")
		if canEdit {
			viewHelpers.Action(open, "PUT")
		}
		row.Call("appendChild", open)
		if current && e.can("DELETE") {
			retire := viewHelpers.Button(func(js.Value, []js.Value) any {
				if !js.Global().Call("confirm", "Retire "+item.Name+"? Existing assignments will still use their published versions.").Bool() || !e.closeEditor() {
					return nil
				}
				ticket := e.questionLoad.Start()
				go func() {
					err := e.client.RequestContext(ticket.Context, http.MethodDelete, e.path+"/"+strconv.Itoa(item.QuestionnaireID), nil, nil)
					if !ticket.Finish(err) {
						return
					}
					if err != nil {
						e.onCompletionMsg("The questionnaire could not be retired.")
						return
					}
					e.FetchItems()
					e.onCompletionMsg("Questionnaire retired.")
				}()
				return nil
			}, e.document, "Retire", "")
			viewHelpers.Action(retire, "DELETE")
			row.Call("appendChild", retire)
		}
		viewHelpers.LayoutAdminRecord(row)
		e.list.Call("appendChild", row)
	}
	viewHelpers.EmptyState(e.list, len(items))
}

func (e *Editor) can(method string) bool {
	return e.app.HasAccess(e.resource, []string{method}, []string{"any"})
}

func (e *Editor) closeEditor() bool {
	if e.EditDiv.Call("querySelector", "form[aria-busy=true]").Truthy() {
		return false
	}
	if e.EditDiv.Call("querySelector", "[data-admin-dirty]").Truthy() &&
		!js.Global().Call("confirm", "Discard unsaved questionnaire edits?").Bool() {
		return false
	}
	e.questionLoad.Cancel()
	e.rowEditor.Close(true)
	return true
}

func (e *Editor) openVersion(item api.PublishedQuestionnaire, edit bool) {
	ticket := e.questionLoad.Start()
	go func() {
		var questionnaire api.Questionnaire
		err := e.client.RequestContext(ticket.Context, http.MethodGet, e.path+"/revisions/"+strconv.Itoa(item.ID), &questionnaire, nil)
		if !ticket.Finish(err) {
			return
		}
		if err != nil {
			e.onCompletionMsg("The version could not be loaded. Select it again to retry.")
			return
		}
		if edit {
			e.renderQuestionnaire(item, questionnaire)
			return
		}
		e.preview(item.Label(), questionnaire.Questions, e.EditDiv)
	}()
}

func (e *Editor) preview(title string, questions []api.Question, target js.Value) {
	target.Set("textContent", "")
	heading := e.document.Call("createElement", "h3")
	heading.Set("textContent", title)
	list := e.document.Call("createElement", "ol")
	for _, question := range questions {
		row := e.document.Call("createElement", "li")
		text := question.Label
		if question.Required {
			text += " (required)"
		}
		if len(question.Options) > 0 {
			text += " · " + strings.Join(question.Options, ", ")
		}
		row.Set("textContent", text)
		list.Call("appendChild", row)
	}
	if len(questions) == 0 {
		list.Set("textContent", "No questions")
	}
	target.Call("append", heading, list)
}

func (e *Editor) onCompletionMsg(message string) { e.feedback.Set("textContent", message) }

func (e *Editor) renderQuestionnaire(item api.PublishedQuestionnaire, questionnaire api.Questionnaire) {
	form := e.document.Call("createElement", "form")
	form.Set("className", "tm-card")
	heading := e.document.Call("createElement", "h2")
	heading.Set("textContent", "Questionnaire draft")
	nameLabel := e.document.Call("createElement", "label")
	name := e.document.Call("createElement", "input")
	name.Set("id", "questionnaire-name")
	name.Set("value", item.Name)
	name.Set("required", true)
	name.Set("maxLength", 255)
	nameLabel.Call("append", "Questionnaire name", name)
	form.Call("append", heading, nameLabel)
	domEvents.Listen(form, "input", func(js.Value, []js.Value) any {
		form.Call("setAttribute", "data-admin-dirty", "")
		return nil
	})
	rows := e.document.Call("createElement", "div")
	form.Call("appendChild", rows)
	addQuestion := func(question api.Question) {
		row := e.document.Call("createElement", "fieldset")
		field := func(label, tag, value string) js.Value {
			wrapper := e.document.Call("createElement", "label")
			input := e.document.Call("createElement", tag)
			input.Set("value", value)
			wrapper.Call("append", label, input)
			row.Call("appendChild", wrapper)
			return input
		}
		key := field("Question key", "input", question.Key)
		key.Set("name", "key")
		key.Set("required", true)
		key.Set("readOnly", question.Key != "")
		key.Set("pattern", "[a-z][a-z0-9_]{0,63}")
		label := field("Question", "input", question.Label)
		label.Set("name", "label")
		label.Set("required", true)
		label.Set("maxLength", 255)
		kind := field("Answer format", "select", "")
		kind.Set("name", "kind")
		for _, format := range []struct{ value, label string }{
			{"multiple_choice", "Multiple choices"}, {"single_choice", "Single choice"}, {"text", "Text"}, {"yes_no", "Yes or no"},
		} {
			option := e.document.Call("createElement", "option")
			option.Set("value", format.value)
			option.Set("textContent", format.label)
			kind.Call("appendChild", option)
		}
		kind.Set("value", "text")
		if question.Type != "" {
			kind.Set("value", question.Type)
		}
		required := field("Required", "input", "")
		required.Set("name", "required")
		required.Set("type", "checkbox")
		required.Set("checked", question.Required)
		options := field("Choices, one per line", "textarea", strings.Join(question.Options, "\n"))
		options.Set("name", "options")
		setOptions := func() {
			isChoice := strings.HasSuffix(kind.Get("value").String(), "_choice")
			options.Get("parentElement").Set("hidden", !isChoice)
			options.Set("required", isChoice)
		}
		domEvents.Listen(kind, "change", func(js.Value, []js.Value) any {
			setOptions()
			return nil
		})
		setOptions()
		remove := viewHelpers.Button(func(js.Value, []js.Value) any {
			row.Call("remove")
			form.Call("setAttribute", "data-admin-dirty", "")
			return nil
		}, e.document, "Remove question", "")
		up := viewHelpers.Button(func(js.Value, []js.Value) any {
			if previous := row.Get("previousElementSibling"); previous.Truthy() {
				rows.Call("insertBefore", row, previous)
				form.Call("setAttribute", "data-admin-dirty", "")
			}
			return nil
		}, e.document, "Move earlier", "")
		row.Call("append", up, remove)
		rows.Call("appendChild", row)
	}
	for _, question := range questionnaire.Questions {
		addQuestion(question)
	}
	add := viewHelpers.Button(func(js.Value, []js.Value) any {
		addQuestion(api.Question{})
		form.Call("setAttribute", "data-admin-dirty", "")
		return nil
	}, e.document, "Add question", "")
	cancel := viewHelpers.Button(func(js.Value, []js.Value) any {
		e.closeEditor()
		return nil
	}, e.document, "Cancel", "")
	publish := viewHelpers.SubmitButton(e.document, "Publish questions", "")
	viewHelpers.StyleButtonPrimary(publish)
	form.Call("append", add, publish, cancel)
	readQuestions := func() []api.Question {

		questions := []api.Question{}
		children := rows.Get("children")
		for index := 0; index < children.Length(); index++ {
			row := children.Index(index)
			field := func(name string) js.Value { return row.Call("querySelector", "[name="+name+"]") }
			question := api.Question{
				Key: field("key").Get("value").String(), Label: field("label").Get("value").String(),
				Type: field("kind").Get("value").String(), Required: field("required").Get("checked").Bool(),
			}
			if strings.HasSuffix(question.Type, "_choice") {
				for _, option := range strings.Split(field("options").Get("value").String(), "\n") {
					if option = strings.TrimSpace(option); option != "" {
						question.Options = append(question.Options, option)
					}
				}
			}
			questions = append(questions, question)
		}
		return questions
	}
	preview := e.document.Call("createElement", "div")
	showPreview := viewHelpers.Button(func(js.Value, []js.Value) any {
		e.preview("Preview", readQuestions(), preview)
		return nil
	}, e.document, "Preview", "")
	form.Call("append", showPreview, preview)
	domEvents.Listen(form, "submit", func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		input := map[string]any{"name": strings.TrimSpace(name.Get("value").String()), "version": item.Version, "questions": readQuestions()}
		method, path := http.MethodPost, e.path
		if item.QuestionnaireID > 0 {
			method, path = http.MethodPut, e.path+"/"+strconv.Itoa(item.QuestionnaireID)
		}
		ticket := e.questionLoad.Start()
		viewHelpers.Pending(form, true)
		go func() {
			var published api.PublishedQuestionnaire
			err := e.client.RequestContext(ticket.Context, method, path, &published, &input)
			if !ticket.Finish(err) {
				return
			}
			viewHelpers.Pending(form, false)
			if err != nil {
				e.onCompletionMsg("Questions could not be published. Check the fields or reopen the editor to load the current revision.")
				return
			}
			e.FetchItems()
			e.onCompletionMsg("Booking questions published.")
		}()
		return nil
	})
	e.EditDiv.Call("appendChild", form)
	name.Call("focus")
}
