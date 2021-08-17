// Copyright 2021 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package ui is for dealing with elements that will be rendered by the ui.
package ui

// NavTab contains the information for a given tab that the user can navigate to.
type NavTab struct {
	// Route provides the route this NavTab redirects to.
	Route string

	// Title is the text shown for the given NavTab.
	Title string
}

// BasePage contains the elements to be rendered by the base.html template.
type BasePage struct {
	// AppName is the name of the Application (i.e. Auth Service).
	AppName string

	// AppVersion is the current version of Auth Service that is deployed.
	AppVersion string

	// Tabs contains the list of tabs that can be navigated to.
	Tabs []NavTab
}

// GetBasePage sets up the basic elements that base.html will
// render.
//
// TODO(cjacomet): Add error return type.
//
// Currently returns no error.
func GetBasePage() *BasePage {
	return &BasePage{
		AppName:    "Auth Service",
		AppVersion: "1",
		Tabs: []NavTab{
			{
				Route: "groups",
				Title: "Groups",
			},
			{
				Route: "#",
				Title: "Changes",
			},
			{
				Route: "#",
				Title: "Lookup",
			},
			{
				Route: "#",
				Title: "Services",
			},
			{
				Route: "#",
				Title: "OAuth",
			},
			{
				Route: "#",
				Title: "IP Allowlists",
			},
			{
				Route: "#",
				Title: "Config",
			},
			{
				Route: "#",
				Title: "API",
			},
		},
	}
}
