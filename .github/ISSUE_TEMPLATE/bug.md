---
name: Problem report
about: Something didn't work as expected
---

**What happened, and what did you expect?**

**Steps to reproduce**

**Where it runs**
- dockarr version (`sudo docker logs dockarr 2>&1 | grep -m1 listening`, or on a Mac `grep -m1 listening ~/dockarr-data/dockarr.log`):
- OS (e.g. Debian 13 VM, macOS 26):
- NAS (e.g. UniFi UNAS, Synology), if it's about the media share:

**Logs**
Linux: `sudo docker logs --tail 200 dockarr`. macOS: `tail -200 ~/dockarr-data/dockarr.log`.
For an app, its page in dockarr has a Logs tab. Remove API keys, passwords and IP addresses you'd rather not share.

```
paste here
```
