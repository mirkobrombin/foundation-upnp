// Command gen writes the vectors the tests read, from goupnp and the Go
// standard library, and checks the requests the tests write.
//
//	go run . > ../testdata/vectors.txt
//	go run . check <report>
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/huin/goupnp"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "check" {
		check(os.Args[2])
		return
	}
	devices()
	responses()
	searches()
	resolves()
}

func h(s string) string { return hex.EncodeToString([]byte(s)) }

const head = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion>`

func service(kind, control string) string {
	return "<service><serviceType>urn:schemas-upnp-org:service:" + kind +
		"</serviceType><serviceId>urn:upnp-org:serviceId:" + kind +
		"</serviceId><SCPDURL>scpd.xml</SCPDURL><controlURL>" + control +
		"</controlURL><eventSubURL>event</eventSubURL></service>"
}

func device(kind, name, udn, services, nested string) string {
	out := "<device><deviceType>urn:schemas-upnp-org:device:" + kind +
		"</deviceType><friendlyName>" + name + "</friendlyName><manufacturer>Example</manufacturer>" +
		"<UDN>" + udn + "</UDN>"
	if services != "" {
		out += "<serviceList>" + services + "</serviceList>"
	}
	if nested != "" {
		out += "<deviceList>" + nested + "</deviceList>"
	}
	return out + "</device>"
}

func devices() {
	cases := []struct{ location, doc string }{
		{"http://192.168.1.20:49152/description.xml", head +
			device("MediaRenderer:1", "Living Room TV", "uuid:1111",
				service("RenderingControl:1", "rc/control")+
					service("ConnectionManager:1", "cm/control")+
					service("AVTransport:1", "avt/control"), "") + "</root>"},
		{"http://192.168.1.30:9197/dmr", head + "<URLBase>http://192.168.1.30:9197/</URLBase>" +
			device("MediaRenderer:1", "[TV] Samsung &amp; Co", "uuid:2222",
				service("AVTransport:1", "/upnp/control/AVTransport1")+
					service("RenderingControl:1", "/upnp/control/RenderingControl1"), "") + "</root>"},
		{"http://10.0.0.5/setup/desc.xml?x=1", head +
			device("MediaServer:1", "Box", "uuid:3333",
				service("ConnectionManager:1", "cm"),
				device("MediaRenderer:1", "Box Player", "uuid:3334",
					service("AVTransport:2", "player/avt"), "")) + "</root>"},
		{"http://[fe80::1]:8080/dev/dev.xml", head +
			device("MediaRenderer:2", "  Kitchen  ", "uuid:4444",
				service("AVTransport:1", "http://[fe80::1]:8081/ctl/avt"), "") + "</root>"},
		{"http://192.168.1.40:1400/xml/device_description.xml", head +
			"<device><deviceType>urn:schemas-upnp-org:device:ZonePlayer:1</deviceType>" +
			"<friendlyName>Speaker</friendlyName><UDN>uuid:5555</UDN><deviceList>" +
			device("MediaRenderer:1", "Speaker Renderer", "uuid:5556",
				service("RenderingControl:1", "/MediaRenderer/RenderingControl/Control")+
					service("AVTransport:1", "/MediaRenderer/AVTransport/Control"), "") +
			"</deviceList><serviceList>" + service("AlarmClock:1", "/AlarmClock/Control") +
			"</serviceList></device></root>"},
		{"http://192.168.1.50/desc.xml", head +
			device("MediaServer:1", "Files", "uuid:6666", service("ContentDirectory:1", "cd"), "") + "</root>"},
	}
	for _, c := range cases {
		fmt.Printf("device %s %s %s\n", h(c.location), h(c.doc), h(expected(c.location, c.doc)))
	}
}

func expected(location, doc string) string {
	var root goupnp.RootDevice
	if err := xml.Unmarshal([]byte(doc), &root); err != nil {
		panic(err)
	}
	base, _ := url.Parse(location)
	root.SetURLBase(base)
	var found *goupnp.Device
	var transport, rendering string
	var visit func(d *goupnp.Device)
	visit = func(d *goupnp.Device) {
		for i := range d.Services {
			s := &d.Services[i]
			if strings.HasPrefix(s.ServiceType, "urn:schemas-upnp-org:service:AVTransport:") && found == nil {
				found = d
				transport = s.ControlURL.URL.String()
			}
			if strings.HasPrefix(s.ServiceType, "urn:schemas-upnp-org:service:RenderingControl:") && rendering == "" {
				rendering = s.ControlURL.URL.String()
			}
		}
		for i := range d.Devices {
			visit(&d.Devices[i])
		}
	}
	visit(&root.Device)
	if found == nil {
		return "error"
	}
	return strings.TrimSpace(found.FriendlyName) + "|" + found.UDN + "|" + transport + "|" + rendering
}

func responses() {
	body := "<root>café ✓</root>"
	write := func(r *http.Response) string {
		var b bytes.Buffer
		if err := r.Write(&b); err != nil {
			panic(err)
		}
		return b.String()
	}
	sized := write(&http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"text/xml"}}, ContentLength: int64(len(body)),
		Body: io.NopCloser(strings.NewReader(body))})
	chunked := write(&http.Response{StatusCode: 500, ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, ContentLength: -1, TransferEncoding: []string{"chunked"},
		Body: io.NopCloser(io.MultiReader(strings.NewReader(body[:7]), strings.NewReader(body[7:])))})
	fmt.Printf("response %s 1 200 %s\n", h(sized), h(body))
	fmt.Printf("response %s 1 500 %s\n", h(chunked), h(body))
	fmt.Printf("response %s 0 0 -\n", h(sized[:len(sized)-3]))
	fmt.Printf("response %s 0 0 -\n", h(chunked[:len(chunked)-5]))
	open := "HTTP/1.0 200 OK\r\nServer: x\r\n\r\n" + body
	fmt.Printf("response %s 0 0 -\n", h(open))
	fmt.Printf("closed %s 200 %s\n", h(open), h(body))
}

func searches() {
	reply := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nEXT:\r\n" +
		"location: http://192.168.1.20:49152/description.xml\r\nSERVER: Linux UPnP/1.0 X/1\r\n" +
		"ST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n" +
		"USN: uuid:1111::urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n"
	fmt.Printf("search %s %s\n", h(reply), h("http://192.168.1.20:49152/description.xml"))
	fmt.Printf("search %s -\n", h("NOTIFY * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\n\r\n"))
}

func resolves() {
	cases := [][2]string{
		{"http://192.168.1.20:49152/description.xml", "avt/control"},
		{"http://192.168.1.20:49152/a/b/desc.xml?x=1", "c/d"},
		{"http://192.168.1.20:49152/a/b/", "/root"},
		{"http://192.168.1.20/a/b", "http://10.0.0.1:80/x"},
		{"http://[fe80::1]:8080/dev/dev.xml", "ctl"},
	}
	for _, c := range cases {
		base, _ := url.Parse(c[0])
		ref, _ := url.Parse(c[1])
		fmt.Printf("resolve %s %s %s\n", h(c[0]), h(c[1]), h(base.ResolveReference(ref).String()))
	}
}

type envelope struct {
	Body struct {
		Action struct {
			XMLName  xml.Name
			Instance string `xml:"InstanceID"`
			URI      string `xml:"CurrentURI"`
			Meta     string `xml:"CurrentURIMetaData"`
			Speed    string `xml:"Speed"`
		} `xml:",any"`
	} `xml:"Body"`
}

type didl struct {
	Item struct {
		Title string `xml:"title"`
		Class string `xml:"class"`
		Res   struct {
			Info string `xml:"protocolInfo,attr"`
			URI  string `xml:",chardata"`
		} `xml:"res"`
	} `xml:"item"`
}

func check(path string) {
	f, err := os.Open(path)
	must(err == nil, "report")
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 1<<20), 1<<20)
	count := 0
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) != 3 {
			continue
		}
		raw, err := hex.DecodeString(fields[2])
		must(err == nil, "hex")
		req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(raw)))
		must(err == nil, fmt.Sprint("request ", fields[1], err))
		checkOne(fields[1], req)
		count++
	}
	fmt.Println("requests", count)
}

func checkOne(name string, req *http.Request) {
	switch name {
	case "search":
		must(req.Method == "M-SEARCH" && req.RequestURI == "*" && req.Host == "239.255.255.250:1900", "search line")
		must(req.Header.Get("MAN") == `"ssdp:discover"` && req.Header.Get("MX") == "2", "search headers")
		must(req.Header.Get("ST") == "urn:schemas-upnp-org:device:MediaRenderer:1", "search target")
		return
	case "get":
		must(req.Method == "GET" && req.URL.Path == "/description.xml" && req.Host == "192.168.1.20:49152", "get")
		return
	}
	must(req.Method == "POST" && req.URL.Path == "/upnp/control/AVTransport1" && req.Host == "[fe80::1]:9197", "post line")
	must(req.Header.Get("SOAPACTION") == `"urn:schemas-upnp-org:service:AVTransport:1#`+name+`"`, "soapaction "+name)
	body, err := io.ReadAll(req.Body)
	must(err == nil && int64(len(body)) == req.ContentLength, "length "+name)
	var env envelope
	must(xml.Unmarshal(body, &env) == nil, "envelope "+name)
	a := env.Body.Action
	must(a.XMLName.Local == name && a.XMLName.Space == "urn:schemas-upnp-org:service:AVTransport:1", "action "+name)
	must(a.Instance == "0", "instance "+name)
	switch name {
	case "Play":
		must(a.Speed == "1", "speed")
	case "SetAVTransportURI":
		uri := "http://192.168.1.2:47200/screen.ts?a=1&b=<2>"
		must(a.URI == uri, "uri")
		var meta didl
		must(xml.Unmarshal([]byte(a.Meta), &meta) == nil, "didl")
		must(meta.Item.Res.URI == uri && meta.Item.Title == `Mirko's "Laptop" & co`, "didl values")
		must(strings.HasPrefix(meta.Item.Res.Info, "http-get:*:video/mp2t:DLNA.ORG_OP=00;"), "protocol info")
		must(meta.Item.Class == "object.item.videoItem", "class")
	}
}

func must(ok bool, what string) {
	if !ok {
		fmt.Fprintln(os.Stderr, "mismatch:", what)
		os.Exit(1)
	}
}
