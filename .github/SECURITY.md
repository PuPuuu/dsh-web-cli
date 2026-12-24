# Security policy

Do not publish authentication tokens, DSH logs containing access URLs, session archives, `.credentials.yaml`, provider API keys, private MCP endpoints or user-specific profile data in public issues.

To report a vulnerability privately, use **Security → Report a vulnerability** (GitHub private vulnerability reporting) for this repository. Include the affected release of `dsh-web-cli`, platform, minimal reproduction using a disposable DSH_WEB_HOME and sanitized evidence. Account abuse, DSH upstream vulnerabilities and third-party plugin defects should be reported to the relevant upstream project, not posted publicly here with real data.

This project does not host model APIs or collect keys. Its tested guarantees are limited to the wrapper's own installation, localhost binding, state validation and lifecycle code; the upstream DSH package is a separate dependency.
