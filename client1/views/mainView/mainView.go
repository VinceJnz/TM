package mainView

import (
	"client1/v2/app/appCore"
	"client1/v2/app/domEvents"
	"client1/v2/app/eventProcessor"
	"client1/v2/app/httpProcessor"
	"client1/v2/views/accessLevelView"
	"client1/v2/views/accessScopeView"
	"client1/v2/views/account/basicAuthLoginView"
	"client1/v2/views/account/logoutView"
	"client1/v2/views/appearanceView"
	"client1/v2/views/bookingStatusView"
	"client1/v2/views/bookingVoucherView"
	"client1/v2/views/contentView"
	"client1/v2/views/gmailCertView"
	"client1/v2/views/myBookingsView"
	"client1/v2/views/myProfileView"
	"client1/v2/views/paymentsView"
	"client1/v2/views/questionnaireView"
	"client1/v2/views/refundsView"
	"client1/v2/views/resourceView"
	"client1/v2/views/seasonView"
	"client1/v2/views/securityGroupView"
	"client1/v2/views/tm2BookingView"
	"client1/v2/views/tm2CatalogueView"
	"client1/v2/views/tm2CycleView"
	"client1/v2/views/tm2EventAdminView"
	"client1/v2/views/tm2MembershipView"
	"client1/v2/views/tm2ResponseView"
	"client1/v2/views/tripCostGroupView"
	"client1/v2/views/tripDifficultyView"
	"client1/v2/views/tripParticipantStatusReport"
	"client1/v2/views/tripStatusView"
	"client1/v2/views/tripTypeView"
	"client1/v2/views/tripView"
	"client1/v2/views/userAgeGroupView"
	"client1/v2/views/userMemberStatusView"
	"client1/v2/views/userView"
	"client1/v2/views/utils/viewHelpers"
	"log"
	"strings"
	"syscall/js"
)

const debugTag = "mainView."

const (
	menuSectionRoot     = "root"
	menuSectionAdmin    = "admin"
	menuSectionSysadmin = "sysadmin"

	menuSectionAdminCaption    = "Administrator"
	menuSectionSysadminCaption = "System Administrator"
)

type MenuChoice int

type editorElement interface {
	Display()
	FetchItems()
	Hide()
	GetDiv() js.Value
	ResetView()
}

type TableData struct {
	MenuList MenuList
}

type buttonElement struct {
	button         js.Value
	defaultDisplay bool
	section        string
}

type sectionElement struct {
	container js.Value
	header    js.Value
	content   js.Value
}

type viewElements struct {
	sidemenu        js.Value
	topmenu         js.Value
	navbar          js.Value
	appBrand        js.Value
	mainContent     js.Value
	statusAnnouncer js.Value
	pageTitle       js.Value
	closeAdmin      js.Value
	userDisplay     js.Value
	myProfileBtn    js.Value
}

type children struct {
}

type menuItemSpec struct {
	title   string
	apiURL  string
	element editorElement
}

func (v *View) buildRootMenuItems() []menuItemSpec {
	return []menuItemSpec{
		{title: "My Bookings", apiURL: myBookingsView.ApiURL, element: myBookingsView.New(v.document, v.events, v.appCore)},
		{title: "My TM2 Bookings", apiURL: "/" + tm2BookingView.Resource, element: tm2BookingView.New(v.document, v.appCore)},
		{title: "My Profile", apiURL: myProfileView.ApiURL, element: myProfileView.New(v.document, v.events, v.appCore)},
		{title: "TM2 Membership", apiURL: "/" + tm2MembershipView.Resource, element: tm2MembershipView.New(v.document, v.appCore)},
		{title: "TM2 Cancellation Exceptions", apiURL: "/" + tm2BookingView.ExceptionResource, element: tm2BookingView.NewExceptions(v.document, v.appCore)},
		{title: "TM2 Questionnaire Responses", apiURL: "/" + tm2ResponseView.Resource, element: tm2ResponseView.New(v.document, v.appCore)},
		{title: "Trip List", apiURL: tripParticipantStatusReport.ApiURL, element: tripParticipantStatusReport.New(v.document, v.events, v.appCore)},
	}
}

func (v *View) buildAdminMenuItems() []menuItemSpec {
	return []menuItemSpec{
		{title: "Booking Vouchers", apiURL: bookingVoucherView.ApiURL, element: bookingVoucherView.New(v.document, v.events, v.appCore)},
		{title: "TM2 Catalogue", apiURL: "/" + tm2CatalogueView.Resource, element: tm2CatalogueView.New(v.document, v.appCore)},
		{title: "TM2 Events", apiURL: "/" + tm2EventAdminView.Resource, element: tm2EventAdminView.New(v.document, v.appCore)},
		{title: "TM2 Membership Cycles", apiURL: "/" + tm2CycleView.Resource, element: tm2CycleView.New(v.document, v.appCore)},
		{title: "TM2 Manual Membership Payments", apiURL: "/" + tm2MembershipView.ManualResource, element: tm2MembershipView.NewManual(v.document, v.appCore)},
		{title: "TM2 Questionnaires", apiURL: "/" + questionnaireView.TM2Resource, element: questionnaireView.NewTM2(v.document, v.appCore)},
		{title: "Payments", apiURL: paymentsView.ApiURL, element: paymentsView.New(v.document, v.events, v.appCore)},
		{title: "Questionnaires", apiURL: questionnaireView.ApiURL, element: questionnaireView.New(v.document, v.appCore)},
		{title: "Refunds", apiURL: refundsView.ApiURL, element: refundsView.New(v.document, v.events, v.appCore)},
		{title: "Trips", apiURL: tripView.ApiURL, element: tripView.New(v.document, v.events, v.appCore)},
		{title: "User", apiURL: userView.ApiURL, element: userView.New(v.document, v.events, v.appCore)},
	}
}

func (v *View) buildSysadminMenuItems() []menuItemSpec {
	return []menuItemSpec{
		{title: "Access Level", apiURL: accessLevelView.ApiURL, element: accessLevelView.New(v.document, v.events, v.appCore)},
		{title: "Appearance", apiURL: appearanceView.ApiURL, element: appearanceView.New(v.document, v.appCore)},
		{title: "Access Scope", apiURL: accessScopeView.ApiURL, element: accessScopeView.New(v.document, v.events, v.appCore)},
		{title: "Booking Status", apiURL: bookingStatusView.ApiURL, element: bookingStatusView.New(v.document, v.events, v.appCore)},
		{title: "Gateway Credentials", apiURL: gmailCertView.ApiURL, element: gmailCertView.New(v.document, v.events, v.appCore)},
		{title: "Resource", apiURL: resourceView.ApiURL, element: resourceView.New(v.document, v.events, v.appCore)},
		{title: "Season", apiURL: seasonView.ApiURL, element: seasonView.New(v.document, v.events, v.appCore)},
		{title: "Security Group", apiURL: securityGroupView.ApiURL, element: securityGroupView.New(v.document, v.events, v.appCore)},
		{title: "Trip Cost Group", apiURL: tripCostGroupView.ApiURL, element: tripCostGroupView.New(v.document, v.events, v.appCore)},
		{title: "Trip Difficulty", apiURL: tripDifficultyView.ApiURL, element: tripDifficultyView.New(v.document, v.events, v.appCore)},
		{title: "Trip Status", apiURL: tripStatusView.ApiURL, element: tripStatusView.New(v.document, v.events, v.appCore)},
		{title: "Trip Type", apiURL: tripTypeView.ApiURL, element: tripTypeView.New(v.document, v.events, v.appCore)},
		{title: "User Age Group", apiURL: userAgeGroupView.ApiURL, element: userAgeGroupView.New(v.document, v.events, v.appCore)},
		{title: "User Member Status", apiURL: userMemberStatusView.ApiURL, element: userMemberStatusView.New(v.document, v.events, v.appCore)},
	}
}

func (v *View) addMenuItems(items []menuItemSpec, menu js.Value, section string) {
	for _, item := range items {
		v.AddViewItem(item.title, item.apiURL, true, item.element, false, menu, section)
	}
}

type View struct {
	appCore  *appCore.AppCore
	client   *httpProcessor.Client
	document js.Value
	elements viewElements

	events              *eventProcessor.EventProcessor
	CurrentRecord       TableData
	activeMenuTitle     string
	adminReturnHash     string
	activeHash          string
	profileReturnTitle  string
	childElements       map[string]editorElement
	menuButtons         map[string]buttonElement
	menuTitles          map[string]js.Value
	menuSectionsByTitle map[string]string
	menuSections        map[string]sectionElement
	routeByTitle        map[string]string
	titleByRoute        map[string]string
	hashChangeHandler   js.Func
	hashChangeSet       bool
	unloadHandler       js.Func
	unloadHandlerSet    bool
	authResolved        bool
	Children            children
}

func New(appCore *appCore.AppCore) *View {
	v := &View{
		appCore:             appCore,
		client:              appCore.HttpClient,
		document:            js.Global().Get("document"),
		childElements:       map[string]editorElement{},
		menuButtons:         map[string]buttonElement{},
		menuTitles:          map[string]js.Value{},
		menuSectionsByTitle: map[string]string{},
		menuSections:        map[string]sectionElement{},
		routeByTitle:        map[string]string{},
		titleByRoute:        map[string]string{},
	}

	v.events = eventProcessor.New()
	v.events.AddEventHandler(eventProcessor.EventTypeDisplayMessage, v.displayMessage)
	v.events.AddEventHandler(eventProcessor.EventTypeResetMenu, v.resetMenuEvent)
	v.events.AddEventHandler(eventProcessor.EventTypeUpdateMenu, v.updateMenu)
	v.events.AddEventHandler(eventProcessor.EventTypeLoginComplete, v.loginComplete)
	v.events.AddEventHandler(eventProcessor.EventTypeLogoutComplete, v.logoutComplete)
	log.Printf("%v %v", debugTag+"New()", "Main view created")
	return v
}

func (v *View) Setup() {
	viewHelpers.ApplyBaseTheme(v.document)

	// Create new body element and other page elements
	newBody := v.document.Call("createElement", "body")
	newBody.Set("id", debugTag+"body")

	// Add the navbar to the body
	v.elements.navbar = v.document.Call("createElement", "div")
	v.elements.navbar.Set("className", "navbar")
	newBody.Call("appendChild", v.elements.navbar)

	// Add the sidemenu to the body
	v.elements.sidemenu = v.document.Call("createElement", "div")
	v.elements.sidemenu.Set("id", "sideMenu")
	v.elements.sidemenu.Set("className", "sidemenu")
	newBody.Call("appendChild", v.elements.sidemenu)

	// Add mainContent to the body
	v.elements.mainContent = v.document.Call("createElement", "div")
	v.elements.mainContent.Set("id", "mainContent")
	v.elements.mainContent.Set("className", "main")
	newBody.Call("appendChild", v.elements.mainContent)
	v.elements.closeAdmin = viewHelpers.Button(func(js.Value, []js.Value) any {
		go v.closeAdminPage()
		return nil
	}, v.document, "Close page", "closeAdminPage")
	v.elements.closeAdmin.Set("className", "btn btn-secondary tm-admin-close")
	v.elements.closeAdmin.Set("hidden", true)
	v.elements.mainContent.Call("appendChild", v.elements.closeAdmin)

	// Add the menu icon to the navbar
	menuIcon := v.document.Call("createElement", "button")
	menuIcon.Set("type", "button")
	menuIcon.Set("className", "tm-menu-toggle")
	menuIcon.Call("setAttribute", "aria-label", "Open menu")
	menuIcon.Call("setAttribute", "aria-controls", "sideMenu")
	menuIcon.Call("setAttribute", "aria-expanded", "false")
	menuIcon.Set("id", "menuIcon")
	menuIcon.Set("title", "Open menu")
	menuIcon.Set("innerHTML", "&#9776;")
	domEvents.Listen(menuIcon, "click", func(this js.Value, args []js.Value) any {
		v.toggleSideMenu()
		return nil
	})
	v.elements.navbar.Call("appendChild", menuIcon)

	appTitle := "Trip Manager"
	brand := js.Global().Get("TM_BRAND")
	if !brand.IsUndefined() && !brand.IsNull() {
		appTitle = brand.Get("name").String()
	}
	brandClick := func() {
		element := v.childElements["Home"]
		v.navigateTo("Home", true, element, true)
	}
	v.elements.appBrand = viewHelpers.HRef(brandClick, v.document, appTitle, "appBrand")
	if !brand.IsUndefined() && !brand.IsNull() && brand.Get("logo").Bool() {
		image := v.document.Call("createElement", "img")
		image.Set("alt", "")
		image.Set("src", "/site-logo?v="+js.Global().Get("String").Invoke(brand.Get("version")).String())
		v.elements.appBrand.Call("prepend", image)
	}
	v.elements.appBrand.Set("className", "menu-item")
	v.elements.appBrand.Set("title", "Go to Home")
	v.elements.navbar.Call("appendChild", v.elements.appBrand)

	// Add the pageTitle to the navbar
	v.elements.pageTitle = v.document.Call("createElement", "div")
	v.elements.pageTitle.Set("id", "pageTitle")
	v.elements.pageTitle.Set("tabIndex", -1)
	v.elements.navbar.Call("appendChild", v.elements.pageTitle)

	// Add the topmenu to the navbar
	v.elements.topmenu = v.document.Call("createElement", "div")
	v.elements.topmenu.Set("id", "topMenu")
	v.elements.topmenu.Set("className", "right-align")
	v.elements.navbar.Call("appendChild", v.elements.topmenu)

	// Add the userDisplay to the navbar
	v.elements.userDisplay = v.document.Call("createElement", "div")
	v.elements.userDisplay.Set("id", "userDisplay")
	v.elements.topmenu.Set("className", "right-align")
	v.elements.navbar.Call("appendChild", v.elements.userDisplay)
	domEvents.Listen(v.document, "keydown", func(this js.Value, args []js.Value) any {
		if len(args) == 0 {
			return nil
		}
		if args[0].Get("key").String() == "Escape" {
			v.closeSideMenu()
		}
		return nil
	})

	loginTopView := basicAuthLoginView.New(v.document, v.events, v.appCore)

	// Add auth action buttons to the top navbar; visibility is controlled by auth state.
	v.AddViewItem("Logout", "", true, logoutView.New(v.document, v.events, v.appCore), false, v.elements.topmenu, menuSectionRoot)
	v.AddViewItem("Login", "", true, loginTopView, false, v.elements.topmenu, menuSectionRoot)

	// Add all the menu options to the sidemenu
	closeMenu := viewHelpers.HRef(v.closeSideMenu, v.document, "\u00d7", "sideMenuClose")
	closeMenu.Set("className", "menu-item")
	closeMenu.Call("setAttribute", "aria-label", "Close menu")
	v.elements.sidemenu.Call("appendChild", closeMenu)
	v.AddViewItem("Login / Register", "", true, basicAuthLoginView.New(v.document, v.events, v.appCore), true, v.elements.sidemenu, menuSectionRoot)
	homeContent := contentView.New(v.document, v.appCore, "home", "Home")
	aboutContent := contentView.New(v.document, v.appCore, "about", "About")
	contactContent := contentView.New(v.document, v.appCore, "contact", "Contact")
	v.AddViewItem("Home", "", true, homeContent, true, v.elements.sidemenu, menuSectionRoot)
	v.AddViewItem("About", "", true, aboutContent, true, v.elements.sidemenu, menuSectionRoot)
	v.AddViewItem("Contact", "", true, contactContent, true, v.elements.sidemenu, menuSectionRoot)

	v.addMenuItems(v.buildRootMenuItems(), v.elements.sidemenu, menuSectionRoot)

	adminMenu := v.AddMenuSection(menuSectionAdminCaption, menuSectionAdmin, false, v.elements.sidemenu)
	sysadminMenu := v.AddMenuSection(menuSectionSysadminCaption, menuSectionSysadmin, false, v.elements.sidemenu)

	v.addMenuItems(v.buildAdminMenuItems(), adminMenu, menuSectionAdmin)

	// Top-menu profile shortcut targets dedicated myProfile route/view.
	if profileElement, ok := v.childElements["My Profile"]; ok && profileElement != nil {
		profileOnClick := func() {
			if strings.EqualFold(v.activeMenuTitle, "My Profile") {
				returnTitle := strings.TrimSpace(v.profileReturnTitle)
				if returnTitle == "" {
					returnTitle = "Home"
				}
				returnElement, ok := v.childElements[returnTitle]
				if !ok {
					returnTitle = "Home"
					returnElement = v.childElements[returnTitle]
				}
				v.navigateTo(returnTitle, true, returnElement, true)
				return
			}

			current := strings.TrimSpace(v.activeMenuTitle)
			if current != "" && !strings.EqualFold(current, "My Profile") {
				v.profileReturnTitle = current
			}
			v.navigateTo("My Profile", true, profileElement, true)
		}
		v.elements.myProfileBtn = viewHelpers.HRef(profileOnClick, v.document, "My Profile", "topMenuMyProfile")
		v.elements.myProfileBtn.Set("className", "menu-item")
		if route, routeOK := v.routeByTitle["My Profile"]; routeOK {
			v.elements.myProfileBtn.Set("href", "#"+route)
		}
		v.elements.myProfileBtn.Get("style").Call("setProperty", "display", "none")
		v.elements.topmenu.Call("appendChild", v.elements.myProfileBtn)
	}

	v.addMenuItems(v.buildSysadminMenuItems(), sysadminMenu, menuSectionSysadmin)

	log.Printf("%v %v", debugTag+"Setup()", "Menu items added")

	v.elements.statusAnnouncer = v.document.Call("createElement", "div")
	v.elements.statusAnnouncer.Set("id", "statusAnnouncer")
	v.elements.statusAnnouncer.Set("className", "tm-visually-hidden")
	v.elements.statusAnnouncer.Call("setAttribute", "role", "status")
	v.elements.statusAnnouncer.Call("setAttribute", "aria-atomic", "true")
	v.elements.mainContent.Call("appendChild", v.elements.statusAnnouncer)

	// Replace the existing body with the new body
	v.document.Get("documentElement").Call("replaceChild", newBody, v.document.Get("body"))
	v.setTopAuthAction(false)

	// Check if the menu items can be loaded, i.e. is the user authenticated?
	v.MenuProcess() // Load the menu
	v.setupRouting()
}

func (v *View) Destroy() {
	if v == nil {
		return
	}
	if gateways := v.childElements["Gateway Credentials"]; gateways != nil {
		gateways.Hide()
	}
	window := js.Global().Get("window")
	if v.hashChangeSet {
		window.Call("removeEventListener", "hashchange", v.hashChangeHandler)
		v.hashChangeHandler.Release()
		v.hashChangeHandler = js.Func{}
		v.hashChangeSet = false
	}
	if v.unloadHandlerSet {
		window.Call("removeEventListener", "beforeunload", v.unloadHandler)
		v.unloadHandler.Release()
		v.unloadHandler = js.Func{}
		v.unloadHandlerSet = false
	}
}

// onCompletionMsg handles sending an event to display a message (e.g. error message or success message)
func (editor *View) onCompletionMsg(Msg string) {
	editor.events.ProcessEvent(eventProcessor.Event{Type: eventProcessor.EventTypeDisplayMessage, DebugTag: debugTag, Data: Msg})
}

func (v *View) ResetViewItems() {
	for _, element := range v.childElements {
		if element != nil {
			element.ResetView()
		}
	}
}

func (v *View) AddViewItem(title, ApiURL string, menuAction bool, element editorElement, defaultDisplay bool, menu js.Value, section string) {
	var buttonName string
	v.childElements[title] = element // Store new element in map

	// buttonName needs to be the same as the resource name so that we can enable/disable the display of the buttons
	// depending on security access the user has to the url they provide access to.
	if ApiURL == "" {
		buttonName = strings.TrimPrefix(strings.ToLower(title), "/")
	} else {
		buttonName = strings.TrimPrefix(strings.ToLower(ApiURL), "/")
	}

	onClickFn := v.menuOnClick(title, menuAction, element)            // Set up menu onClick function
	fetchBtn := viewHelpers.HRef(onClickFn, v.document, title, title) // Set up menu button
	if menuAction {
		route := v.buildRoute(title, ApiURL)
		v.routeByTitle[title] = route
		v.titleByRoute[route] = title
		fetchBtn.Set("href", "#"+route)
	}
	fetchBtn.Set("className", "menu-item")
	if !defaultDisplay {
		fetchBtn.Get("style").Call("setProperty", "display", "none")
	}

	if section == "" {
		section = menuSectionRoot
	}
	v.menuTitles[title] = fetchBtn
	v.menuSectionsByTitle[title] = section
	v.menuButtons[buttonName] = buttonElement{button: fetchBtn, defaultDisplay: defaultDisplay, section: section}
	menu.Call("appendChild", fetchBtn) // Append the button to the side menu
	if element != nil {
		if section == menuSectionAdmin || section == menuSectionSysadmin {
			root := element.GetDiv()
			root.Get("classList").Call("add", "tm-admin")
			for _, event := range []string{"input", "change"} {
				domEvents.Listen(root, event, func(_ js.Value, args []js.Value) any {
					form := args[0].Get("target").Call("closest", "form")
					if form.Truthy() {
						form.Call("setAttribute", "data-admin-dirty", "")
					}
					return nil
				})
			}
		}
		v.elements.mainContent.Call("appendChild", element.GetDiv()) // Append the new element div to the main content
	}
}

func (v *View) AddMenuSection(title, section string, defaultDisplay bool, menu js.Value) js.Value {
	htmlID := "menuSection" + strings.ReplaceAll(strings.ToLower(title), " ", "")
	container := viewHelpers.Div(v.document, "", htmlID)
	header := viewHelpers.HRef(func() { v.toggleMenuSection(section) }, v.document, title, htmlID+"Header")
	header.Set("aria-expanded", "false")
	header.Set("className", "menu-section-header")
	content := viewHelpers.Div(v.document, "", htmlID+"Items")
	content.Get("style").Call("setProperty", "padding-left", "16px")
	content.Get("style").Call("setProperty", "display", "none")
	container.Call("appendChild", header)
	container.Call("appendChild", content)
	if !defaultDisplay {
		container.Get("style").Call("setProperty", "display", "none")
	}
	menu.Call("appendChild", container)
	v.menuSections[section] = sectionElement{container: container, header: header, content: content}
	return content
}

func (v *View) toggleMenuSection(section string) {
	val, ok := v.menuSections[section]
	if !ok {
		return
	}
	if val.content.Get("style").Get("display").String() == "none" {
		val.content.Get("style").Call("removeProperty", "display")
		val.header.Set("aria-expanded", "true")
		val.header.Get("classList").Call("add", "btn-active")
	} else {
		val.content.Get("style").Call("setProperty", "display", "none")
		val.header.Set("aria-expanded", "false")
		val.header.Get("classList").Call("remove", "btn-active")
	}
}

func (v *View) setActiveMenuTitle(title string) {
	for _, button := range v.menuTitles {
		button.Get("classList").Call("remove", "menu-item-active")
	}

	selected, ok := v.menuTitles[title]
	if !ok {
		return
	}

	selected.Get("classList").Call("add", "menu-item-active")

	section, ok := v.menuSectionsByTitle[title]
	if !ok || section == menuSectionRoot {
		return
	}

	val, ok := v.menuSections[section]
	if !ok {
		return
	}
	val.container.Get("style").Call("removeProperty", "display")
	val.content.Get("style").Call("removeProperty", "display")
	val.header.Set("aria-expanded", "true")
	val.header.Get("classList").Call("add", "btn-active")
}

func (v *View) setupRouting() {
	v.hashChangeHandler = js.FuncOf(func(this js.Value, args []js.Value) any {
		v.applyRouteFromLocation()
		return nil
	})
	v.hashChangeSet = true
	window := js.Global().Get("window")
	window.Call("addEventListener", "hashchange", v.hashChangeHandler)
	v.unloadHandler = js.FuncOf(func(this js.Value, args []js.Value) any {
		v.Destroy()
		return nil
	})
	v.unloadHandlerSet = true
	window.Call("addEventListener", "beforeunload", v.unloadHandler)
	v.applyRouteFromLocation()
}

func (v *View) isPublicPage(pageTitle string) bool {
	title := strings.TrimSpace(pageTitle)
	return strings.EqualFold(title, "Login / Register") ||
		strings.EqualFold(title, "Login") ||
		strings.EqualFold(title, "Home") ||
		strings.EqualFold(title, "About") ||
		strings.EqualFold(title, "Contact")
}

func (v *View) applyRouteFromLocation() {
	hash := js.Global().Get("location").Get("hash").String()
	route := normalizeHashRoute(hash)
	title, ok := v.titleByRoute[route]
	if !ok {
		title = "Home"
	}

	// During initial load, wait for menuUser/session restoration before
	// enforcing auth redirects for protected routes.
	if !v.authResolved && !v.isPublicPage(title) {
		return
	}

	if !v.canFetchViewData(title) {
		redirectTitle := "Login / Register"
		if _, exists := v.childElements[redirectTitle]; !exists {
			redirectTitle = "Home"
		}

		v.onCompletionMsg("Please login to access " + title + ". Redirecting to " + redirectTitle + ".")
		element := v.childElements[redirectTitle]
		v.navigateTo(redirectTitle, true, element, false)
		v.updateRoute(redirectTitle)
		return
	}

	element := v.childElements[title]
	v.navigateTo(title, true, element, false)
	if !ok || hash == "" {
		v.updateRoute(title)
	}
}

func (v *View) buildRoute(title, apiURL string) string {
	if strings.EqualFold(strings.TrimSpace(title), "Home") {
		return "/"
	}
	if apiURL != "" {
		route := strings.ToLower(strings.TrimSpace(apiURL))
		if !strings.HasPrefix(route, "/") {
			route = "/" + route
		}
		return route
	}
	slug := strings.ToLower(strings.TrimSpace(title))
	slug = strings.ReplaceAll(slug, "&", "")
	slug = strings.ReplaceAll(slug, "/", "-")
	slug = strings.ReplaceAll(slug, " ", "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "/"
	}
	return "/" + slug
}

func normalizeHashRoute(hash string) string {
	route := strings.TrimSpace(strings.TrimPrefix(hash, "#"))
	if route == "" || route == "/" {
		return "/"
	}
	if queryIdx := strings.Index(route, "?"); queryIdx >= 0 {
		route = route[:queryIdx]
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	return strings.ToLower(route)
}

func (v *View) updateRoute(title string) {
	route, ok := v.routeByTitle[title]
	if !ok {
		return
	}
	newHash := "#" + route
	location := js.Global().Get("location")
	if location.Get("hash").String() == newHash {
		return
	}
	location.Set("hash", newHash)
}

func (v *View) canFetchViewData(pageTitle string) bool {
	if v.isPublicPage(pageTitle) {
		return true
	}

	return v.appCore.GetUser().UserID > 0
}

func (v *View) hideAllChildViews() {
	for _, child := range v.childElements {
		if child != nil {
			child.Hide()
		}
	}
}

func (v *View) closeAdminPage() {
	activeTitle := v.activeMenuTitle
	root := v.childElements[activeTitle].GetDiv()
	forms := root.Call("querySelectorAll", "form[data-admin-dirty]")
	for i := 0; i < forms.Length(); i++ {
		if forms.Index(i).Call("getClientRects").Length() > 0 {
			if !viewHelpers.Confirm(root, "Discard unsaved changes and close this page?") || v.activeMenuTitle != activeTitle {
				return
			}
			break
		}
	}

	target := v.adminReturnHash
	title := v.titleByRoute[normalizeHashRoute(target)]
	button, exists := v.menuTitles[title]
	if target == "" || title == "" || !v.canFetchViewData(title) || (exists && button.Get("style").Get("display").String() == "none") {
		target = "#/"
	}
	v.adminReturnHash = ""
	js.Global().Get("history").Call("replaceState", js.Null(), "", target)
	v.applyRouteFromLocation()
	v.adminReturnHash = ""
	v.elements.pageTitle.Call("focus")
}

func (v *View) navigateTo(PageTitle string, menuAction bool, element editorElement, updateRoute bool) {
	v.closeSideMenu() // onclick, close the side menu
	if menuAction {   // Some menu items do nothing else
		section := v.menuSectionsByTitle[PageTitle]
		administration := section == menuSectionAdmin || section == menuSectionSysadmin
		location := js.Global().Get("location")
		if administration && v.activeMenuTitle != PageTitle {
			v.adminReturnHash = v.activeHash
			if updateRoute {
				v.adminReturnHash = location.Get("hash").String()
			}
		}
		v.elements.closeAdmin.Set("hidden", !administration)
		if current := v.childElements[v.activeMenuTitle]; current != nil {
			viewHelpers.CancelDialogs(current.GetDiv())
		}
		// Defensive hide to avoid stale views being visible after auth/menu transitions.
		v.hideAllChildViews()
		v.activeMenuTitle = PageTitle                      // Set new menu choice
		v.elements.pageTitle.Set("textContent", PageTitle) // set the title for the element when it is displayed
		v.setActiveMenuTitle(PageTitle)
		if element != nil { // Some menu choices do not display an element
			element.Display() // Display new editor
			if v.canFetchViewData(PageTitle) {
				element.FetchItems() // Fetch new editor data
			} else {
				v.onCompletionMsg("Please login to load this view.")
			}
		}
		if updateRoute {
			v.updateRoute(PageTitle)
		}
		v.activeHash = location.Get("hash").String()
	}
}

func (v *View) menuOnClick(PageTitle string, menuAction bool, element editorElement) func() {
	fn := func() { // Create a function to hide the current element and display the new element
		v.navigateTo(PageTitle, menuAction, element, true)
	}
	return fn
}

func (v *View) toggleSideMenu() {
	if v.elements.sidemenu.Get("style").Get("width").String() == "250px" {
		v.closeSideMenu()
	} else {
		v.openSideMenu()
	}
}

func (v *View) closeSideMenu() {
	v.document.Call("getElementById", "menuIcon").Call("setAttribute", "aria-expanded", "false")
	v.elements.sidemenu.Get("style").Set("width", "0")
	v.elements.mainContent.Get("style").Set("marginLeft", "0")
}

func (v *View) openSideMenu() {
	v.document.Call("getElementById", "menuIcon").Call("setAttribute", "aria-expanded", "true")
	v.elements.sidemenu.Get("style").Set("width", "250px")
	v.elements.mainContent.Get("style").Set("marginLeft", "250px")
}
