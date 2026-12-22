// Package identity is what ytre is called on a person's computer: its name,
// and every name, folder, link and address an installed copy is found by. A
// distribution gives its own in a data file, which the build compiles into
// the program. Without one, ytre has plain names of its own, so the two can
// be installed side by side.
package identity

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// Identity is one distribution's data file. Once something is installed by
// these names they never change: an update finds it by them.
type Identity struct {
	Name        string `json:"name"`        // what people read; the macOS app, the disk image and the menu entry
	Program     string `json:"program"`     // the program on the command line; on Linux also its folder and its menu entry's file
	Window      string `json:"window"`      // the launcher beside the program, which the desktop, files and links open
	Stem        string `json:"stem"`        // how the versioned installers' file names start
	Bundle      string `json:"bundle"`      // the macOS bundle ID, with .dmg for the disk image
	Setup       string `json:"setup"`       // the Windows installer's AppId
	Folder      string `json:"folder"`      // the program's folder on Windows
	Data        string `json:"data"`        // the data folder, in the person's config folder
	Scheme      string `json:"scheme"`      // of links that open it
	Files       string `json:"files"`       // the Windows registry's class for .webapp files
	Rank        string `json:"rank"`        // macOS: Owner or Alternate, how it is ranked to open .webapp files
	Certificate string `json:"certificate"` // names the certificate a device trusts for direct access
	Address     string `json:"address"`     // where it answers on this computer
	Direct      string `json:"direct"`      // the first port for its devices on the same network; each app's is from there up
	Cookie      string `json:"cookie"`      // names the cookie that signs a device in, as cookies ignore the port
	Site        string `json:"site"`        // the domain with its downloads and the apps it offers, or none
	Pages       string `json:"pages"`       // the domain of people's pages through the hub, or none
	Privacy     string `json:"privacy"`     // where its privacy policy is, without https://, or none
	Terms       string `json:"terms"`       // and the terms of its services

	// The Windows package, as the Microsoft Store's Partner Center gives them.
	Package       string `json:"package"`       // its name
	Publisher     string `json:"publisher"`     // the subject of the certificate it is signed with
	PublisherName string `json:"publisherName"` // who publishes it, as people read it
}

// A distribution's file takes the place of ytre.json as the program is built
// (installers/identity.py). It is never read from the network or a folder.
//
//go:embed ytre.json
var file []byte

// This is the identity the program was built with.
var This = built()

func built() Identity {
	id, err := Parse(file)
	if err != nil {
		panic("the build's identity: " + err.Error())
	}
	return id
}

// Say is a text for people or systems with this build's name in it, for each
// {product}, and its possessive for each {product's}.
func Say(text string) string {
	its := This.Name + "'s"
	if strings.HasSuffix(This.Name, "s") {
		its = This.Name + "'"
	}
	return strings.NewReplacer("{product}", This.Name, "{product's}", its).Replace(text)
}

// What the installers' scripts, file names and registry entries can take.
var (
	nameIs    = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9 ._-]{0,38}[A-Za-z0-9])?$`)
	fileIs    = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]{0,38}[A-Za-z0-9])?$`)
	schemeIs  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,38}$`)
	domainIs  = regexp.MustCompile(`^(?:[a-z0-9-]+(?:\.[a-z0-9-]+)+)?$`)
	pageIs    = regexp.MustCompile(`^(?:[a-z0-9-]+(?:\.[a-z0-9-]+)+(?:/[a-z0-9-]+)+)?$`)
	addressIs = regexp.MustCompile(`^127\.0\.0\.1:[1-9][0-9]{3,4}$`)
	portIs    = regexp.MustCompile(`^[1-9][0-9]{3,4}$`)
	packageIs = regexp.MustCompile(`^[A-Za-z0-9.-]{3,50}$`)
	subjectIs = regexp.MustCompile(`^CN=[A-Za-z0-9-]{1,64}$`)
	rankIs    = regexp.MustCompile(`^(?:Owner|Alternate)$`)
)

// Parse reads a data file: every field, and no other.
func Parse(b []byte) (Identity, error) {
	var id Identity
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&id); err != nil {
		return Identity{}, err
	}
	for field, want := range map[string]*regexp.Regexp{
		"Name": nameIs, "Program": fileIs, "Window": fileIs, "Stem": fileIs, "Bundle": fileIs, "Setup": fileIs, "Folder": nameIs,
		"Data": fileIs, "Scheme": schemeIs, "Files": fileIs, "Rank": rankIs, "Certificate": nameIs, "Address": addressIs,
		"Direct": portIs, "Cookie": schemeIs,
		"Site": domainIs, "Pages": domainIs, "Privacy": pageIs, "Terms": pageIs,
		"Package": packageIs, "Publisher": subjectIs, "PublisherName": nameIs,
	} {
		// field is a name in this file's own table.
		// nosemgrep: go.lang.security.audit.unsafe-reflect-by-name.unsafe-reflect-by-name
		if v := reflect.ValueOf(id).FieldByName(field).String(); !want.MatchString(v) {
			return Identity{}, fmt.Errorf("%s can't be %q", field, v)
		}
	}
	return id, nil
}
