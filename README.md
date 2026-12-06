# upnp

UPnP pieces for sending video to a media renderer on the local network, for Foundation
programs. Nothing here opens a socket: the functions write and read the messages, and the
program carries them.

- `SearchRequest(RendererType(), seconds)` writes an SSDP search to send over UDP to
  `SearchAddress()`; `ReadSearchReply` reads each answer into the description address.
- `GetRequest` asks for a description and `ReadResponse` reads the answer, sized, chunked or
  ended by the connection; it fails with `Incomplete()` while bytes are missing.
- `ReadRenderer` reads a description, embedded devices included, into the renderer's name, UDN
  and the control addresses of AVTransport and RenderingControl. Addresses are resolved against
  URLBase or the description address; one without a leading slash is read from the root of the
  host, as devices mean it.
- `SetUriRequest`, `PlayRequest` and `StopRequest` write AVTransport actions. `SetUriRequest`
  describes the address as a live MPEG transport stream in DIDL-Lite. `ReadActionReply` gives
  the UPnP error of a refusal.
- `StreamResponse` writes the head of the answer to a renderer that fetches that stream.

## Use

```
dependency upnp ^0.1.0 registry foundation
```

```foundation
import upnp

fn pointAt(description String, location String, stream String) Result<String, String> {
    const renderer = upnp.ReadRenderer(description, location) else reason {
        return .Err(reason)
    }
    const control = upnp.ReadAddress(renderer.Transport) else reason {
        return .Err(reason)
    }
    .Ok(upnp.SetUriRequest(control, stream, "Screen"))
}
```

`gen/` writes the vectors from goupnp and the Go standard library with
`go run . > ../testdata/vectors.txt`. With `UPNP_REPORT` set, the tests write their requests,
and `go run . check <report>` reads them with net/http and encoding/xml.

## License

MIT OR Apache-2.0.
