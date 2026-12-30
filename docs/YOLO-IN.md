# YOLO In (experimental Windows pairing)

YOLO In is an opt-in, temporary authenticated session between two authorized devices. It does not run on startup or elevate privileges automatically.

1. On the host, select **YOLO In · Gerar** and approve the access notice.
2. Share the generated invitation privately with the intended operator.
3. On the client, paste it in the remote address field and select **YOLO In · Entrar**. Use the terminal input to interact with the authenticated session.
4. Select **Parar** on the host, or close the window, to end the session. There is no fixed duration for an established SSH connection. The invitation for new SSH authentication expires after 15 minutes.

The invitation contains confidential temporary credentials. Anyone who obtains a copy may impersonate the invited peer before the invitation expires, while the host is running. After expiry, the server rejects new SSH authentication; existing authenticated SSH connections remain active until closed or revoked. Do not publish or log it. The host restricts the tunnel to its generated peer identity and requires the corresponding SSH key. Credentials are kept in a private temporary directory and removed on normal session teardown.

Terminal and file access follow the privileges of the host Bloodcat process. Administrator access requires local Windows approval; YOLO In does not bypass UAC. SSH local forwarding remains subject to the existing loopback policy. Other services and ports, including performance tests, remain available through their existing explicit controls. Remote screen control is an optional experimental BloodDesk session in the 0.0.4 preview; independent agent selection is not implemented.

Validation: invitation format and private directory tests on Windows, offline GUI checks, and an authenticated tunnel in an isolated Linux loopback network against the original client. A live Windows-to-Windows connection remains to be verified. This experimental feature is included in v0.0.3. Do not treat it as production-certified remote administration.

## Capability matrix

| Capability | Availability |
| --- | --- |
| Terminal | Directly through the authenticated YOLO In session |
| Files | Host SSH/SFTP services under the same authorized privileges; the current GUI Join opens a terminal, not a visual file manager |
| Local port forwarding | Host SSH loopback forwarding policy; no unrestricted automatic port exposure |
| Ping, Share folder/port, CP, LS, Forward, Browse, SOCKS, Performance, Web | Original explicit Bloodcat controls and CLI remain available; these do not automatically inherit the YOLO In invitation |
| Administrator | Host must explicitly grant Windows elevation locally |
| Screen and input | Optional BloodDesk visual invitation in 0.0.4 preview; live visual validation pending |

## BloodDesk visual-session preview

The optional [BloodDesk companion profile](../integrations/blooddesk/README.md) adds an explicit **Gerar + Tela** invitation to the 0.0.4 preview build. The native viewer uses the authenticated local SSH tunnel; the host must opt into screen/input access. The stable v0.0.3 release does not include this companion. Do not treat the visual session as verified until the end-to-end tests pass.
