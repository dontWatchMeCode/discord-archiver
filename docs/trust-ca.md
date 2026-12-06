# Trust the Root CA

On first startup, the proxy also generates a local MITM root CA next to the database:

- `ca.crt`
- `ca.key`

If those files already exist, they are reused. If only one exists, startup fails so trust does not silently break.

You must trust `ca.crt` in the relevant client trust stores before Discord will accept the proxy certificate.

On Linux, that often means both the system trust store and the NSS database used by Chromium/Electron apps:

```bash
sudo cp ~/.local/share/discord-archiver/ca.crt /usr/local/share/ca-certificates/discord-archiver.crt
sudo update-ca-certificates
certutil -d sql:$HOME/.pki/nssdb -A -t "C,," -n discord-archiver -i ~/.local/share/discord-archiver/ca.crt
```

`certutil` is usually provided by `libnss3-tools`.
