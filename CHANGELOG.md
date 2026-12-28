# Changelog

## [1.44.0](https://github.com/rstreamlabs/rstream-go/compare/v1.43.0...v1.44.0) (2026-12-28)


### Features

* add FIPS QUIC client profile ([3d1ae7c](https://github.com/rstreamlabs/rstream-go/commit/3d1ae7c65219658e56ad207c6088e60d863fe7e6))
* add FIPS-compatible WebTTY profile ([e9d1a78](https://github.com/rstreamlabs/rstream-go/commit/e9d1a78657c6b229ceba76e11f0c1c58ac1a355f))
* add phase-one FIPS client profile ([1ac8820](https://github.com/rstreamlabs/rstream-go/commit/1ac88207bdd0a631384619af784a28913c467343))
* **auth:** support bounded delegated token lifetimes ([91ae162](https://github.com/rstreamlabs/rstream-go/commit/91ae16293bcb06e59d4ae9d7ee0bb8ed1522166a))
* **auth:** support bounded delegated token lifetimes ([0da99c8](https://github.com/rstreamlabs/rstream-go/commit/0da99c8da56464e95f34c8f1eb2bd51789ceb4aa))
* **auth:** support workspace caller identity in SDK and CLI validation ([a16ede0](https://github.com/rstreamlabs/rstream-go/commit/a16ede092bb5b193a63890dfc802d71169653aee))
* **cli:** enroll service device keys under their workspace token ([16aa7ba](https://github.com/rstreamlabs/rstream-go/commit/16aa7bafbf2f266d598d3705c80352cdac16d2b3))
* **cli:** highlight available updates in ui, forward and files ([9904875](https://github.com/rstreamlabs/rstream-go/commit/9904875f01a66f895e4fb045f58fa12300326df5))
* **cli:** negotiate owner-aware enrollment and preserve token identities ([a56d844](https://github.com/rstreamlabs/rstream-go/commit/a56d8448e382c56667b910644f9b0f442b51b639))
* **cli:** select projects by name and open the UI before selecting a context ([7bc2937](https://github.com/rstreamlabs/rstream-go/commit/7bc293727f0de3670a413894ee59a3b8bca1a8ed))
* **cli:** share files through an embedded read-only WebDAV server ([fcfc1c5](https://github.com/rstreamlabs/rstream-go/commit/fcfc1c5e2ba991397affcf340bbf3e78679c7097))
* **cli:** show available updates in the interactive inventory ([889e691](https://github.com/rstreamlabs/rstream-go/commit/889e6918521645a3fc73ef8a08e2b34a753a85ad))
* **doctor:** expose reusable Go diagnostic API ([#149](https://github.com/rstreamlabs/rstream-go/issues/149)) ([1452575](https://github.com/rstreamlabs/rstream-go/commit/1452575d3fcef4fe30a2b76d53504eb85ded17bf))
* **files:** add read-only Pion WebRTC backend ([49c1424](https://github.com/rstreamlabs/rstream-go/commit/49c142424c0a3314d30fa2caa0e2c05d21d85b12))
* **files:** add writable WebDAV and optional browser UI ([#147](https://github.com/rstreamlabs/rstream-go/issues/147)) ([b6e4d65](https://github.com/rstreamlabs/rstream-go/commit/b6e4d6518327a12a0dc9ca86557d45970b2e7ad3))
* **files:** integrate file sharing with transport-aware WebTTY and FIPS policy ([9ed4aa7](https://github.com/rstreamlabs/rstream-go/commit/9ed4aa7adf9655f69638fad59f4a6f88cf7b8e26))
* **filesystem:** add conditional atomic uploads and durable receipts ([#158](https://github.com/rstreamlabs/rstream-go/issues/158)) ([a7e457e](https://github.com/rstreamlabs/rstream-go/commit/a7e457ee149adcbe939cd3f4b095f6fc04d9f19e))
* **http:** add tunnel CORS configuration and Files browser access ([#155](https://github.com/rstreamlabs/rstream-go/issues/155)) ([feb1750](https://github.com/rstreamlabs/rstream-go/commit/feb1750a6c48f673482c56e31bc189c75eebe12a))
* issue scoped Engine tokens locally or through managed delegation ([#217](https://github.com/rstreamlabs/rstream-go/issues/217)) ([8a8e584](https://github.com/rstreamlabs/rstream-go/commit/8a8e584dc67b452a52f9d918cf651d0f0dfd463e))
* **mcp:** discover protected previews without exposing guest secrets ([972c1ea](https://github.com/rstreamlabs/rstream-go/commit/972c1ea69f20dc1d356303922468b38db14371d2))
* **mcp:** discover protected previews without exposing guest secrets ([8d6e86f](https://github.com/rstreamlabs/rstream-go/commit/8d6e86f1fe594092f7f0485f4f141f1c958bac3d))
* **mcp:** embed shared Control plane contracts ([c221263](https://github.com/rstreamlabs/rstream-go/commit/c221263c8eb6dfe15d3cae9e5c580d70fe4d69cf))
* **mcp:** embed shared Control plane contracts ([65de461](https://github.com/rstreamlabs/rstream-go/commit/65de46118956367234a6e87f2c646c8b4d694cd2))
* **mcp:** expose API contracts and align TURN schemas ([69aff4d](https://github.com/rstreamlabs/rstream-go/commit/69aff4dbe7b7dce5524423ef02e14bf548c06272))
* **mtls:** support external executable signers in CLI and config ([b2177ef](https://github.com/rstreamlabs/rstream-go/commit/b2177ef227f3ebaf0b2dd4c48f1fecc7896fe897))
* **release:** support verified promotion retries ([#97](https://github.com/rstreamlabs/rstream-go/issues/97)) ([ed48df0](https://github.com/rstreamlabs/rstream-go/commit/ed48df0a367cbe324513ece77d54354dc3c6e9f1))
* report forward transport provenance ([3af96d3](https://github.com/rstreamlabs/rstream-go/commit/3af96d31a5125fa99194b82a8b14ab1f679258d5))
* **runtime:** negotiate bounded control liveness ([63b8732](https://github.com/rstreamlabs/rstream-go/commit/63b873278e8aaa3314dd4e4c949ef387b9ccb048))
* **runtime:** negotiate bounded control liveness ([42745b2](https://github.com/rstreamlabs/rstream-go/commit/42745b2dc6cb236d9b1a1b2c2c93bd60d08b4358))
* select local or remote TURN issuance for the active identity ([#215](https://github.com/rstreamlabs/rstream-go/issues/215)) ([e75a422](https://github.com/rstreamlabs/rstream-go/commit/e75a422f3d061877dde2bf463554cbc63f748215))
* support Engine mTLS API discovery and managed TURN renewal ([e5c425e](https://github.com/rstreamlabs/rstream-go/commit/e5c425eea71fcb61dc2effb1b2d058b78973e036))
* support Engine mTLS API discovery and managed TURN renewal ([4697cef](https://github.com/rstreamlabs/rstream-go/commit/4697cefa5343e76e4bae8943d18ccfe18a688b79))
* **transport:** qualify the Go DTLS 1.3 samples ([c087f0d](https://github.com/rstreamlabs/rstream-go/commit/c087f0d8adebb99b9ed785ddabd9c39e79115cc0))
* **tunnels:** share HTTP services and read-only files with guests ([b13ee4d](https://github.com/rstreamlabs/rstream-go/commit/b13ee4d32dae3e8d767a4ef6b300c37c6ccede11))
* **tunnels:** share HTTP services and read-only files with guests ([ea290c7](https://github.com/rstreamlabs/rstream-go/commit/ea290c793b2ad8770719477d91626447a3f73b57))
* watch client and tunnel inventory across reconnects ([#214](https://github.com/rstreamlabs/rstream-go/issues/214)) ([bad9ebd](https://github.com/rstreamlabs/rstream-go/commit/bad9ebd16e2e35743f7e9774a20d3d83b664244f))
* **webtty:** add detached execution handles and confirmed process termination ([9401247](https://github.com/rstreamlabs/rstream-go/commit/940124707ea64415da9b603b9fa0aa40920e54f0))
* **webtty:** authenticate key generations and separate live keys from archive access ([e0170e7](https://github.com/rstreamlabs/rstream-go/commit/e0170e751e15a7c05ca139f42038e66ff863313e))
* **webtty:** bound command capture and preserve independent forwarders ([dfb8c95](https://github.com/rstreamlabs/rstream-go/commit/dfb8c95a2f4f3c358989f80bb8d0850d7fb43edc))
* **webtty:** confirm managed execution identity and gate detached sessions ([5a93162](https://github.com/rstreamlabs/rstream-go/commit/5a931628f975a8c7cfed25da400bbb304e0ce5d5))
* **webtty:** negotiate key exchange and endpoint signatures for devices and sessions ([#252](https://github.com/rstreamlabs/rstream-go/issues/252)) ([2d82708](https://github.com/rstreamlabs/rstream-go/commit/2d82708f024a1b57c9715e7357d188b17d5e015f))
* **webtty:** request explicit termination and retain native results ([f54abb6](https://github.com/rstreamlabs/rstream-go/commit/f54abb657fc75bca4eb95e48a1abccf8f0a98c83))
* **webtty:** select complete crypto suites under independent policies ([0c0a0a0](https://github.com/rstreamlabs/rstream-go/commit/0c0a0a0fdead9a7c7eb282b4fbbb203d437011a2))
* **webtty:** show identity algorithms and verify named operator replay ([480b4e3](https://github.com/rstreamlabs/rstream-go/commit/480b4e3f5efaf21b1f5d506ba3eabfc781c40e19))
* **webtty:** start detached commands with orderly reader disconnect ([b0fd677](https://github.com/rstreamlabs/rstream-go/commit/b0fd677a65d60a68f6238cab6fa4788bddbb3e15))
* **webtty:** stop managed sessions through authorized CLI and MCP control ([ef23302](https://github.com/rstreamlabs/rstream-go/commit/ef2330245d8ec3c995f828d9b7c9b116799a04fb))
* **webtty:** support explicit hybrid identities with X-Wing HPKE ([b1877bf](https://github.com/rstreamlabs/rstream-go/commit/b1877bf17848cd60c3e40983f2d6da9cb40b53eb))
* **webtty:** support P-384 certificates on internal WebTransport ([34e804c](https://github.com/rstreamlabs/rstream-go/commit/34e804cd13a4ecef40aa8f26b0ac78bf73bccd60))


### Bug Fixes

* **api:** reconnect inventory watches after graceful HTTP/3 shutdown ([87335ad](https://github.com/rstreamlabs/rstream-go/commit/87335adc595ef130bf40f283f386eccca3818a1f))
* apply verified ICE URL snapshot patch to builds ([71dd8d1](https://github.com/rstreamlabs/rstream-go/commit/71dd8d1da7ea8c656217eb28f06f8c90f9ebd50c))
* apply verified ICE URL snapshot patch to builds ([8f807d7](https://github.com/rstreamlabs/rstream-go/commit/8f807d70319a14649c38d3a2f60499f0f9b53e4e))
* bound connection setup and try alternate IP addresses ([#164](https://github.com/rstreamlabs/rstream-go/issues/164)) ([7e67fe2](https://github.com/rstreamlabs/rstream-go/commit/7e67fe2af37e014fd95433514c2c9879c8949f3f))
* **build:** keep the Linux transport probe out of other runtime builds ([d5b86ae](https://github.com/rstreamlabs/rstream-go/commit/d5b86ae3a46f79b7c453a29544e561ce848c6cd0))
* **build:** match CI protobuf generation and document Engine prerequisite ([f2124d8](https://github.com/rstreamlabs/rstream-go/commit/f2124d836e4a53780d98a12272db2c57808789f0))
* **build:** support spaces in checkout and Go tool paths ([0c8721a](https://github.com/rstreamlabs/rstream-go/commit/0c8721ab5935c15a30e7c667d5d6f4442754d293))
* **build:** support spaces in checkout and Go tool paths ([645394a](https://github.com/rstreamlabs/rstream-go/commit/645394a9d901d6df2426e978f34f486399e660ff))
* **build:** use the Go module tag for local release builds ([8c4887d](https://github.com/rstreamlabs/rstream-go/commit/8c4887d7b2a8b0e1fc67a24d504f1ec77c1f60ed))
* **ci:** keep regression checks aligned with CLI validation ([#142](https://github.com/rstreamlabs/rstream-go/issues/142)) ([72216e9](https://github.com/rstreamlabs/rstream-go/commit/72216e925ff5211940e9b48e73929ae917909ec6))
* **ci:** use configured token for release certification ([a289395](https://github.com/rstreamlabs/rstream-go/commit/a289395f71b91180a0081be0bf45b102a750fdc0))
* **ci:** use configured token for release certification ([99b66a9](https://github.com/rstreamlabs/rstream-go/commit/99b66a9e989743ea9bdc1a9ac6ff8adde6f15bda))
* **ci:** verify the exact published MCP server version ([4260a98](https://github.com/rstreamlabs/rstream-go/commit/4260a98859e74d3b2798bdc18e1b5d5370efbadb))
* **ci:** verify the exact published MCP server version ([177eccf](https://github.com/rstreamlabs/rstream-go/commit/177eccfc8c85f883bea080c2bb63e1bc09bed9fd))
* **cli:** highlight update warnings in interactive forward and files output ([3291b9a](https://github.com/rstreamlabs/rstream-go/commit/3291b9a6c8aa71e800bf9e07ffec43896f843420))
* **cli:** keep file sharing status rows stable across reconnects ([09f785a](https://github.com/rstreamlabs/rstream-go/commit/09f785a8b09abd23b7a10b95f90b58e6726463e3))
* **cli:** keep project refresh errors readable in the target picker ([8382bb3](https://github.com/rstreamlabs/rstream-go/commit/8382bb38639adf99954d3248ca7bdbccb3cdbbe0))
* **cli:** make doctor deep capability-aware ([#88](https://github.com/rstreamlabs/rstream-go/issues/88)) ([cd92a46](https://github.com/rstreamlabs/rstream-go/commit/cd92a46bfde6d7e509be22e90b9af90a057b475d))
* **cli:** preserve the status screen background on yellow warnings ([c2702ff](https://github.com/rstreamlabs/rstream-go/commit/c2702ff969ef0a866af666cf64504454dee8b5c9))
* **cli:** reject unsupported raw datagram publication ([6e0b2ae](https://github.com/rstreamlabs/rstream-go/commit/6e0b2ae8ff32db293a7f9cfe87f0ca7fce82b845))
* **cli:** reject unsupported raw datagram publication ([39b3f47](https://github.com/rstreamlabs/rstream-go/commit/39b3f47b4f1f382701e41d6b11a89844b0b399fa))
* **cli:** restore compact forward status output ([#113](https://github.com/rstreamlabs/rstream-go/issues/113)) ([53a74e9](https://github.com/rstreamlabs/rstream-go/commit/53a74e92dbff417489e6f61fdf794cfedce0c0a2))
* **cli:** verify Engine credentials without listing resources ([#216](https://github.com/rstreamlabs/rstream-go/issues/216)) ([8a09f30](https://github.com/rstreamlabs/rstream-go/commit/8a09f305b2cc818e9f488324d9370b92caa9d4fd))
* **controlplane:** isolate transient connection state ([#80](https://github.com/rstreamlabs/rstream-go/issues/80)) ([24b7df7](https://github.com/rstreamlabs/rstream-go/commit/24b7df7994ae39a72334972b0e41e43b849a1066))
* distinguish native Engine handshakes from HTTP responses in diagnostics ([0eb2e54](https://github.com/rstreamlabs/rstream-go/commit/0eb2e54c422ba41d6b4bdf6373b5b42ed9cbf9be))
* **dns:** decouple destination family from resolver connectivity ([dd9f439](https://github.com/rstreamlabs/rstream-go/commit/dd9f439776e18f1626c7fa708b1e1b7bcba19f63))
* **dns:** separate destination family from resolver transport ([46f9d28](https://github.com/rstreamlabs/rstream-go/commit/46f9d286c29e6c05e9574b9fb55e09de7f04fb21))
* **doctor:** report restricted health access as a warning ([d448c8b](https://github.com/rstreamlabs/rstream-go/commit/d448c8ba54c91776b77cf9179f4a36768e9f051b))
* **doctor:** report restricted health access as a warning ([5b577a8](https://github.com/rstreamlabs/rstream-go/commit/5b577a81fe469a0cf9c12a97c2a83af6ca70814c))
* **doctor:** warn when TLS succeeds without tunnel ALPN ([4ae5a6e](https://github.com/rstreamlabs/rstream-go/commit/4ae5a6e6d2e8d8cbd34eb86957a6ea8e967bc8cc))
* enforce exact FIPS module identity ([f0dc4b0](https://github.com/rstreamlabs/rstream-go/commit/f0dc4b02e52fcce5299af9f7ca7fafeca9f2dd17))
* **examples:** build the Docker demo from the bundled whoami server ([505e4c4](https://github.com/rstreamlabs/rstream-go/commit/505e4c4c55337c59aeb67918a790abcac75565e3))
* **examples:** close private servers cleanly and fit MASQUE datagrams to the tunnel ([be06d26](https://github.com/rstreamlabs/rstream-go/commit/be06d268cbc95a60a03f59a223b3839fcceaf4f5))
* **examples:** close private servers cleanly and size MASQUE packets for the tunnel ([3744b46](https://github.com/rstreamlabs/rstream-go/commit/3744b46ce675646a4926ffa7047081cf16105204))
* **examples:** fit nested QUIC packets in the datagram tunnel ([7d35f8d](https://github.com/rstreamlabs/rstream-go/commit/7d35f8db28897ef0b0a6196bcf0bc74f16e56b86))
* **files:** align and simplify CLI status ([80ddfe2](https://github.com/rstreamlabs/rstream-go/commit/80ddfe28a61ec9c6d64716f4ba5d9c78a958e87a))
* **files:** align and simplify CLI status ([3e029fc](https://github.com/rstreamlabs/rstream-go/commit/3e029fcb222b3077c4330a59a0c3f1dc2c002717))
* **files:** align the browser manifest with its reviewed sources ([50b572a](https://github.com/rstreamlabs/rstream-go/commit/50b572a50b5a928de5cb01de21e01f409e72f9c0))
* **files:** allow upload state outside the exported root ([#173](https://github.com/rstreamlabs/rstream-go/issues/173)) ([f2d12a2](https://github.com/rstreamlabs/rstream-go/commit/f2d12a2a02fd6b050e7d3819f6881f0643e5880f))
* **files:** bound UDP writes during WebRTC negotiation ([b03110e](https://github.com/rstreamlabs/rstream-go/commit/b03110e25f4a4af9a0c5a980541afc06e3fbd5aa))
* **files:** clear unavailable controls when browser access expires ([3f18932](https://github.com/rstreamlabs/rstream-go/commit/3f189324a33352f8009a143d091ecdf627a1731b))
* **files:** coordinate new external journals in private state ([#177](https://github.com/rstreamlabs/rstream-go/issues/177)) ([f11c050](https://github.com/rstreamlabs/rstream-go/commit/f11c0502a19a3c76a9e90994d4701d52c50faf68))
* **files:** embed stable navigation and compact product controls ([9b597f2](https://github.com/rstreamlabs/rstream-go/commit/9b597f2b9382ff986cca2a0454976530bc2e2f60))
* **files:** harden concurrent activity reporting ([ffe154c](https://github.com/rstreamlabs/rstream-go/commit/ffe154c9c2cb2ddde73a786e128e6599767dd7a6))
* **files:** preserve embedded UI bytes on Windows checkouts ([f5c8d6a](https://github.com/rstreamlabs/rstream-go/commit/f5c8d6a80ea0debb47442367de988eedc54d641a))
* **files:** release discovery responses before legacy downloads ([381d82b](https://github.com/rstreamlabs/rstream-go/commit/381d82b983625cf22a990f504413dce49f0abc57))
* **files:** report transfers and project availability ([dffbd79](https://github.com/rstreamlabs/rstream-go/commit/dffbd79019b576a8e01a80d540e8082dd03e8675))
* **files:** report transfers and project availability ([affe937](https://github.com/rstreamlabs/rstream-go/commit/affe937e708f1a770191eba1866c7beec20ddfe4))
* **files:** show what to do when browser access expires ([c0ebacc](https://github.com/rstreamlabs/rstream-go/commit/c0ebacc518f91160d0c3395d47f3c4e1d0c903af))
* **filesystem:** avoid hashing existence-only preconditions ([#160](https://github.com/rstreamlabs/rstream-go/issues/160)) ([0981a74](https://github.com/rstreamlabs/rstream-go/commit/0981a74607911e65d84a8837a1529847b44e92c2))
* **filesystem:** return upload refusals before draining request bodies ([a8b8825](https://github.com/rstreamlabs/rstream-go/commit/a8b88253ae4aad9066f9b0fabf96f7b9e23e3dde))
* **fips:** satisfy strict profile static analysis ([51beac2](https://github.com/rstreamlabs/rstream-go/commit/51beac2241d7655e7c5f36bb0a1e3a637f8b6b41))
* **fips:** validate managed proxy transport delegate ([d10d602](https://github.com/rstreamlabs/rstream-go/commit/d10d602ead44c836931afdd27f7a5732b2ad8292))
* **fips:** validate managed proxy transport delegate ([bcde628](https://github.com/rstreamlabs/rstream-go/commit/bcde628c434dad72c8f20db95a7c40d33b554616))
* **go:** reconnect inventory watches after a transient TLS alert ([5f359d3](https://github.com/rstreamlabs/rstream-go/commit/5f359d3df6486d061cc9003191845557f8e3ac59))
* **go:** reconnect inventory watches after a transient TLS alert ([d0de65a](https://github.com/rstreamlabs/rstream-go/commit/d0de65aaf9182a0827f929f01b5ef2da915cd88e))
* honor context cancellation during control handshake ([410706e](https://github.com/rstreamlabs/rstream-go/commit/410706ef94076e8588c3631505a1a9c568975fb5))
* honor context cancellation during control handshake ([37a8f97](https://github.com/rstreamlabs/rstream-go/commit/37a8f975a113147de473fcd6378c5541468e8cc9))
* join reconciler shutdown and bound discovery retries ([#210](https://github.com/rstreamlabs/rstream-go/issues/210)) ([e650cca](https://github.com/rstreamlabs/rstream-go/commit/e650cca34edd96c22d1d1e7d580e28c7bbc51e24))
* keep UI usable with restricted client and tunnel inventory ([891a8de](https://github.com/rstreamlabs/rstream-go/commit/891a8de253252e37146e7b57a3bafe44a11be783))
* keep UI usable with restricted inventory ([ea46c9f](https://github.com/rstreamlabs/rstream-go/commit/ea46c9f5af7aa733cb93d20c6a2e492bdbf1278d))
* **mcp:** answer pings during concurrent tool calls and validate HTTP versions ([aa27751](https://github.com/rstreamlabs/rstream-go/commit/aa277513fed4883adf0c7b907f0866b268086816))
* **mcp:** isolate WebTTY command input from protocol stdin ([bd76954](https://github.com/rstreamlabs/rstream-go/commit/bd76954a177dab696d6b7239752f5c2b8c9204a2))
* **netcat:** preserve rstream stream semantics ([f4a8f64](https://github.com/rstreamlabs/rstream-go/commit/f4a8f64e55134355f1e5d7c961b9ab1c17509cf8))
* preserve caller deadlines on late Engine reads ([a052c65](https://github.com/rstreamlabs/rstream-go/commit/a052c65195ac98e673f675ba9588b4cb2c7510f6))
* preserve caller deadlines on late Engine reads ([62ff0bc](https://github.com/rstreamlabs/rstream-go/commit/62ff0bc923ef0863877f2ca342703921f8348a88))
* preserve explicit login rights and use server presets by default ([1ea09c6](https://github.com/rstreamlabs/rstream-go/commit/1ea09c6b38b5fae9f8240995d35da1b4146e8786))
* preserve verified patch bytes on Windows ([5459ed9](https://github.com/rstreamlabs/rstream-go/commit/5459ed94fa4db61edc4d964aceb867a936de6774))
* preserve WebTransport admission after stale client ([787389b](https://github.com/rstreamlabs/rstream-go/commit/787389b157d5e00a94563fc1d5c8e3057a80706e))
* preserve WebTransport admission after stale client ([5e7697f](https://github.com/rstreamlabs/rstream-go/commit/5e7697fbf06fbce1f6851411e6b04aa8cdd9fc5a))
* read a tunnel by ID through Engine inventory ([97643a8](https://github.com/rstreamlabs/rstream-go/commit/97643a88e75bf23279ffa24eb8c73bc4439713c8))
* read a tunnel by ID through Engine inventory ([fa2b2ac](https://github.com/rstreamlabs/rstream-go/commit/fa2b2ac3bf223ec39ea7c2376899c9a1d0f19ce4))
* read the TURN allocation hint from the signed PAT header ([59612ef](https://github.com/rstreamlabs/rstream-go/commit/59612ef5634b79afd6c5caaf9a772f5f88737528))
* recognize relay allocation on scoped personal tokens ([51d17eb](https://github.com/rstreamlabs/rstream-go/commit/51d17eb883db36a688f8da3f0d93b3bb180b81a9))
* recover tunnels after transport and Docker discovery outages ([#209](https://github.com/rstreamlabs/rstream-go/issues/209)) ([770ed58](https://github.com/rstreamlabs/rstream-go/commit/770ed5817518f4d4f44166da33fb0460bef925fe))
* **release:** add npm-only recovery scope ([#102](https://github.com/rstreamlabs/rstream-go/issues/102)) ([9bc3c99](https://github.com/rstreamlabs/rstream-go/commit/9bc3c996bae4b9757b77378b6629242d4e81fa99))
* **release:** allow gated draft verification ([#96](https://github.com/rstreamlabs/rstream-go/issues/96)) ([c93916e](https://github.com/rstreamlabs/rstream-go/commit/c93916e56792834ea58fb9a75517bdcadadea747))
* **release:** authenticate private npm checkout ([f06f50f](https://github.com/rstreamlabs/rstream-go/commit/f06f50f4c88a8911eda1bb91ac03a8502f869522))
* **release:** authenticate private npm checkout ([8486e28](https://github.com/rstreamlabs/rstream-go/commit/8486e28e18083c36863e1473461850f0719ff3a6))
* **release:** decouple npm promotion channel ([#101](https://github.com/rstreamlabs/rstream-go/issues/101)) ([24664ad](https://github.com/rstreamlabs/rstream-go/commit/24664ad0398dba1503258e7c4f5af82557e41d45))
* **release:** isolate candidate tests and omit macOS archive metadata ([7ba1872](https://github.com/rstreamlabs/rstream-go/commit/7ba1872d0146a6c8d465e1b651a16da1d7df6f32))
* **release:** isolate candidate tests and omit macOS archive metadata ([668cca9](https://github.com/rstreamlabs/rstream-go/commit/668cca98878540af5b19a8c6db394bfe93281176))
* **release:** keep npm lockfile version aligned ([8ae1cb2](https://github.com/rstreamlabs/rstream-go/commit/8ae1cb219fedde7fe5f596fb8c521103bc520574))
* **release:** keep npm lockfile version aligned ([bd6263a](https://github.com/rstreamlabs/rstream-go/commit/bd6263ac26152714a65ac899338084fb804a323f))
* **release:** load promotion policy from main ([#95](https://github.com/rstreamlabs/rstream-go/issues/95)) ([649f947](https://github.com/rstreamlabs/rstream-go/commit/649f94725347a094a68feacab9a4df1c8663af60))
* **release:** replace obsolete NuGet installation commands ([#165](https://github.com/rstreamlabs/rstream-go/issues/165)) ([1447681](https://github.com/rstreamlabs/rstream-go/commit/1447681151017e0a729e709634ea9bb0a36927d7))
* **release:** resolve draft candidates from release list ([#93](https://github.com/rstreamlabs/rstream-go/issues/93)) ([24cf9a3](https://github.com/rstreamlabs/rstream-go/commit/24cf9a31e1223b8825d9b82f5c52bd721d0cfc35))
* **release:** resume interrupted package uploads without overwriting objects ([#167](https://github.com/rstreamlabs/rstream-go/issues/167)) ([8f9b498](https://github.com/rstreamlabs/rstream-go/commit/8f9b498f4d108863eeedcd4cde02e440d605dec8))
* **release:** select immutable OCI image reference ([13b7104](https://github.com/rstreamlabs/rstream-go/commit/13b710430aee91ccada9e9c123d1a2503655c924))
* **release:** select immutable OCI image reference ([0793498](https://github.com/rstreamlabs/rstream-go/commit/07934980f023eeab80764e16b646cd5cbdcdd353))
* **release:** trust promotion restore policy ([#99](https://github.com/rstreamlabs/rstream-go/issues/99)) ([cca385a](https://github.com/rstreamlabs/rstream-go/commit/cca385aca4ae50213b7ddc535616fe0eedfad9b2))
* **release:** verify nested candidate archives ([#98](https://github.com/rstreamlabs/rstream-go/issues/98)) ([66f894c](https://github.com/rstreamlabs/rstream-go/commit/66f894c33485b6b70a27e61b0ace2fd8fbfefd03))
* require explicit Engine confirmation when verifying an identity ([e272591](https://github.com/rstreamlabs/rstream-go/commit/e272591b6a6fe12af5f8ff742fe48816589ff6b1))
* require Go 1.27.4 for the HTTP security patch ([6bf7874](https://github.com/rstreamlabs/rstream-go/commit/6bf787402dfde647085fa9ad4453e1e30bbab68c))
* retry timed-out API reads on a fresh HTTP/3 connection ([4144112](https://github.com/rstreamlabs/rstream-go/commit/41441124df5b5880903aa82718003414245fa235))
* **runtime:** drain sessions across control reconnects ([3acccdc](https://github.com/rstreamlabs/rstream-go/commit/3acccdc3e1c6669c4bb2af700efef95e204d957e))
* **runtime:** preserve coalesced handshake payloads ([c62a8b0](https://github.com/rstreamlabs/rstream-go/commit/c62a8b0cd08534573833fd938c50c66cb6174bbb))
* **runtime:** publish tunnels atomically ([22297f9](https://github.com/rstreamlabs/rstream-go/commit/22297f936ec7a130ba71f6f386f21082f5477de3))
* **security:** require Go 1.27.4 for HTTP clients and servers ([22873d8](https://github.com/rstreamlabs/rstream-go/commit/22873d8b9216a794cc2ea8d950dbc4abf677dcf5))
* support private datagram self-dial on one QUIC connection ([#176](https://github.com/rstreamlabs/rstream-go/issues/176)) ([dafc303](https://github.com/rstreamlabs/rstream-go/commit/dafc303ce5e5b13f5b88965f5ed3431aa3607de6))
* **transport:** identify HTTP prefixes in native Engine replies ([7dcb75e](https://github.com/rstreamlabs/rstream-go/commit/7dcb75e0bfb94b2225f27a8d50ef572f5fd41cd6))
* **transport:** negotiate WebSocket proxies once for WebTTY and WatchWS ([2ee1e9b](https://github.com/rstreamlabs/rstream-go/commit/2ee1e9b89f5bbcefc9db02fd65adb7e0e90e551c))
* **transport:** negotiate WebSocket proxies once for WebTTY and WatchWS ([ea4e2d6](https://github.com/rstreamlabs/rstream-go/commit/ea4e2d6afc069ed68ca3b5b32234a35551bbd677))
* **transport:** qualify Go transport recovery with reviewed dependencies ([7b64123](https://github.com/rstreamlabs/rstream-go/commit/7b6412387b64f0be5ba26846b97ee91ca20d8b4b))
* **turn:** separate relay domain from authentication realm ([b3b29c3](https://github.com/rstreamlabs/rstream-go/commit/b3b29c3a481205884544d0ba0a899bb940805c77))
* use Go 1.27.5 and scan reachable SDK dependencies ([be53379](https://github.com/rstreamlabs/rstream-go/commit/be53379001b05708c1982a59aee552f3ca725555))
* use patched Go and HTTP dependencies for the release ([818be8a](https://github.com/rstreamlabs/rstream-go/commit/818be8ac11922bb08e8ed211cedc9c88603324da))
* **webtty:** accept approved enrollment key algorithms ([c12b152](https://github.com/rstreamlabs/rstream-go/commit/c12b1528b55356361d7da3fd069311ba5876ddd5))
* **webtty:** acknowledge sessions before streaming output ([ca4db0a](https://github.com/rstreamlabs/rstream-go/commit/ca4db0ab77a6a062ef8be7b9c1aa3cc920431491))
* **webtty:** align shutdown across transports ([bec5d16](https://github.com/rstreamlabs/rstream-go/commit/bec5d16de8436beaa9a41b47243e2e60c48ef604))
* **webtty:** align shutdown across transports ([a51f9b4](https://github.com/rstreamlabs/rstream-go/commit/a51f9b418594eb467da0d4c43d68141fe6c0872e))
* **webtty:** apply default HTTPS port ([f0361d2](https://github.com/rstreamlabs/rstream-go/commit/f0361d2842e504aab5c2b7438a16bd01be0af92c))
* **webtty:** cancel Windows stdin reads without closing borrowed handles ([9e7d9d6](https://github.com/rstreamlabs/rstream-go/commit/9e7d9d6ba41eacda4d36c8f6502534b947de3c81))
* **webtty:** close WebTransport servers promptly ([5bcada3](https://github.com/rstreamlabs/rstream-go/commit/5bcada39364137410ea79ef759edad9f124d1624))
* **webtty:** close WebTransport servers promptly ([1d4ffba](https://github.com/rstreamlabs/rstream-go/commit/1d4ffbaf3846c7292426e88c3261ca0760f4a5b8))
* **webtty:** discover transports and support engine-only clients ([815bb3a](https://github.com/rstreamlabs/rstream-go/commit/815bb3af4591445dff74b5bd9065edc2a47178ee))
* **webtty:** drain plain session close frames ([bf030b1](https://github.com/rstreamlabs/rstream-go/commit/bf030b1e6f1f051e6cf9f6d3fd453902d3dac352))
* **webtty:** drain plain session close frames ([c2cd1f6](https://github.com/rstreamlabs/rstream-go/commit/c2cd1f69a033babee4636b4858453489d6501417))
* **webtty:** drain responses after stdin closes ([a515629](https://github.com/rstreamlabs/rstream-go/commit/a515629e0c4727a85b0fc8c8240b63246533c630))
* **webtty:** enforce stream terminal ordering ([4abae81](https://github.com/rstreamlabs/rstream-go/commit/4abae8193915290cb4239ba00961c126040bd6ab))
* **webtty:** enforce stream terminal ordering ([ea14c4e](https://github.com/rstreamlabs/rstream-go/commit/ea14c4e4fcfc739a8931c1362edbba109652d46d))
* **webtty:** forward CLI stdin and qualify native process results ([58eb455](https://github.com/rstreamlabs/rstream-go/commit/58eb4551aff05c09a453ae5b1980b51551a0d1a4))
* **webtty:** isolate WebTransport connections sharing an address ([9bd3ba2](https://github.com/rstreamlabs/rstream-go/commit/9bd3ba20ed452e0dbb8687ba40744cdf078917ec))
* **webtty:** preserve approved suites when loading endpoint identities ([acee9ee](https://github.com/rstreamlabs/rstream-go/commit/acee9ee76e961feb92160853b0773143cc5e6d35))
* **webtty:** preserve confirmed stop after reader cleanup ([95aa839](https://github.com/rstreamlabs/rstream-go/commit/95aa839dac1cc07f6134c0dbb25e42cb3c1d3725))
* **webtty:** preserve results for exited Darwin process groups ([1aa8fde](https://github.com/rstreamlabs/rstream-go/commit/1aa8fded610d6fb3d1708faecbf92d5f528c6641))
* **webtty:** preserve terminal modes in bounded JSON capture ([d2a5c8d](https://github.com/rstreamlabs/rstream-go/commit/d2a5c8d1744198ede34e67eefb967b2f53feedf6))
* **webtty:** preserve terminal modes in bounded JSON capture ([3407a43](https://github.com/rstreamlabs/rstream-go/commit/3407a43d44a65df68cb6fc54e9913e6784f82e41))
* **webtty:** read Windows terminal geometry from its screen buffer ([22a9c9b](https://github.com/rstreamlabs/rstream-go/commit/22a9c9b593122fd4bf23b45532c763cf92d6a6d9))
* **webtty:** recognize irreversible Darwin process exit during cleanup ([6f896de](https://github.com/rstreamlabs/rstream-go/commit/6f896dede774865f2b00279e6dc899db6482ed31))
* **webtty:** resolve prepared endpoint identity before MCP validation ([9541bc3](https://github.com/rstreamlabs/rstream-go/commit/9541bc3ea16083d28de5e71c5e12f939dbf8f638))
* **webtty:** retain ordinary execution with legacy relay capabilities ([2dd6fc9](https://github.com/rstreamlabs/rstream-go/commit/2dd6fc9cd44d00b907d2584ae71715b4266044f0))
* **webtty:** treat remote code-zero stream close as clean ([da48084](https://github.com/rstreamlabs/rstream-go/commit/da48084c2ad52a294ad8758d9953814da3312c65))
* **webtty:** treat remote code-zero stream close as clean ([022898e](https://github.com/rstreamlabs/rstream-go/commit/022898e0345c1a2eb7898780c2d956d6c5fc79ac))

## [1.43.0](https://github.com/rstreamlabs/rstream-go/compare/v1.42.0...v1.43.0) (2026-12-28)

### WebTTY key exchange and authentication

* New WebTTY identities in standard builds use X-Wing to protect the session key. Each endpoint verifies both ML-DSA-65 and ECDSA P-384 signatures. Existing identities keep their keys. Run `rstream webtty identity show --name <name>` to check both algorithms.
* With verified keyrings on both endpoints, use `--key-exchange` and `--authentication` to set independent requirements for each session. The Go client reports the negotiated suite in `ClientSession.CryptoSuite`. [Configure negotiated sessions](https://github.com/rstreamlabs/rstream-go/blob/main/docs/webtty/001-server-trust.md#negotiated-sessions)

### Workspace devices

* Match the enrollment profile to the active workspace keyset. New devices in standard builds default to `hybrid` and use separate keys for workspace envelopes and WebTTY. New classical signatures default to ECDSA P-384. For a peer that requires P-256, select `--signature ecdsa-p256-sha256` with the matching profile. [Enroll or rotate a device](https://github.com/rstreamlabs/rstream-go/blob/main/docs/webtty/001-server-trust.md#trust-a-cli-for-workspace-managed-webtty)

## [1.42.0](https://github.com/rstreamlabs/rstream-go/compare/v1.40.1...v1.42.0) (2026-12-27)

### Upgrade

* Upgrade self-hosted Engines to a version that supports protocol 1.4.8 before updating the CLI or Go SDK. Older Engines reject these clients with error `2030`, even for private tunnels.

### Guest access

* Projects in the guest access pilot can share an HTTP service or read-only files by email code, organization sign-in or shared password. Use `--guest-until` to set a deadline. An authorized script can still use a separate tunnel token when `--token-auth` is enabled. [Share an HTTPS link with guests](https://github.com/rstreamlabs/rstream-go/blob/main/docs/022-guest-access.md)
* In Go, set `TunnelProperties.Guest` to choose the audience. Tunnel inventory reports the method without exposing recipients or passwords.
* The local MCP server accepts email and organization policies for previews. Use the CLI for password-protected links.

### Interactive CLI

* `rstream ui` shows when a newer stable CLI is available for your platform. Interactive `forward` and `files` sessions highlight the update without adding color to text or JSON output.
* `rstream files` keeps the status rows in place while connecting and reconnecting.

### File sharing

* When a session expires, the file browser clears the directory listing and offers a sign-in link. If access is denied, it directs visitors to the folder owner.

### Tunnel diagnostics

* `rstream doctor` warns when TLS connects without negotiating the tunnel protocol. Check `details.alpn` in the JSON report.
* When a native tunnel receives an HTTP response, the Go client identifies it in the error message. Check the Engine address and whether the proxy supports `rstrm/1`.

## [1.41.0](https://github.com/rstreamlabs/rstream-go/compare/v1.40.1...47c676cdfe83c54d34bb2bf17879ca8d06e986ae) (2026-12-26)

### CLI update notices

* `rstream ui` shows a yellow notice below the header when a compatible Engine reports a newer stable CLI build for your platform. The notice refreshes when you reconnect or switch contexts. Active WebTTY sessions stay open. ([889e691](https://github.com/rstreamlabs/rstream-go/commit/889e6918521645a3fc73ef8a08e2b34a753a85ad))
* The interactive `rstream forward` and `rstream files` screens highlight the `update` row in yellow and preserve the terminal background. Text and JSON output stay uncolored. ([c2702ff](https://github.com/rstreamlabs/rstream-go/commit/c2702ff969ef0a866af666cf64504454dee8b5c9))

### File sharing

* `rstream files` keeps the status rows in place while connecting and reconnecting. The access policy and forwarding address appear when the tunnel comes online. ([09f785a](https://github.com/rstreamlabs/rstream-go/commit/09f785a8b09abd23b7a10b95f90b58e6726463e3))

## [1.40.1](https://github.com/rstreamlabs/rstream-go/compare/v1.40.0...v1.40.1) (2026-12-19)

### WebSocket connections

* WebTTY now opens the requested tunnel through the Engine proxy. `Client.WatchWS` and `rstream events` negotiate the proxy connection once, even when both an Engine proxy and `HTTPS_PROXY` are configured. ([ea4e2d6](https://github.com/rstreamlabs/rstream-go/commit/ea4e2d6afc069ed68ca3b5b32234a35551bbd677))

### Inventory watches

* After a connection drops during maintenance, an established watch retries a temporary TLS internal error. The last snapshot stays stale until a new snapshot arrives. ([d0de65a](https://github.com/rstreamlabs/rstream-go/commit/d0de65aaf9182a0827f929f01b5ef2da915cd88e))

### HTTP/3

* An inventory watch over HTTP/3 now reconnects when the server closes the connection gracefully. The SDK marks the last snapshot stale until the new one arrives. ([87335ad](https://github.com/rstreamlabs/rstream-go/commit/87335adc595ef130bf40f283f386eccca3818a1f))
* If an inventory read times out, the SDK retries once on a fresh connection within the original deadline. Open event streams can stay on the original connection. ([4144112](https://github.com/rstreamlabs/rstream-go/commit/41441124df5b5880903aa82718003414245fa235))

### Examples

* The Docker and YAML examples use the public `rstream/whoami:1.0.0` image. ([ffec641](https://github.com/rstreamlabs/rstream-go/commit/ffec6411eb56c872019a86a8befaeef9ad5ac848))
* The private examples close their servers on shutdown. The MASQUE examples size datagrams to fit the tunnel. ([be06d26](https://github.com/rstreamlabs/rstream-go/commit/be06d268cbc95a60a03f59a223b3839fcceaf4f5))

### Builds

* When a candidate and a Go module tag point to the same commit, Make now uses the module version for local builds. ([8c4887d](https://github.com/rstreamlabs/rstream-go/commit/8c4887d7b2a8b0e1fc67a24d504f1ec77c1f60ed))
* Tests and formatting now work when the checkout or Go installation path contains spaces. ([645394a](https://github.com/rstreamlabs/rstream-go/commit/645394a9d901d6df2426e978f34f486399e660ff))
* Builds on other platforms skip the Linux transport probe. ([d5b86ae](https://github.com/rstreamlabs/rstream-go/commit/d5b86ae3a46f79b7c453a29544e561ce848c6cd0))
* Release tests use a separate directory for each candidate. Archives exclude macOS metadata. ([668cca9](https://github.com/rstreamlabs/rstream-go/commit/668cca98878540af5b19a8c6db394bfe93281176))

## [1.40.0](https://github.com/rstreamlabs/rstream-go/compare/v1.39.0...v1.40.0) (2026-12-12)


### Features

* issue scoped Engine tokens locally or through managed delegation ([#217](https://github.com/rstreamlabs/rstream-go/issues/217)) ([8a8e584](https://github.com/rstreamlabs/rstream-go/commit/8a8e584dc67b452a52f9d918cf651d0f0dfd463e))
* select local or remote TURN issuance for the active identity ([#215](https://github.com/rstreamlabs/rstream-go/issues/215)) ([e75a422](https://github.com/rstreamlabs/rstream-go/commit/e75a422f3d061877dde2bf463554cbc63f748215))
* watch client and tunnel inventory across reconnects ([#214](https://github.com/rstreamlabs/rstream-go/issues/214)) ([bad9ebd](https://github.com/rstreamlabs/rstream-go/commit/bad9ebd16e2e35743f7e9774a20d3d83b664244f))


### Bug Fixes

* **ci:** verify the exact published MCP server version ([4260a98](https://github.com/rstreamlabs/rstream-go/commit/4260a98859e74d3b2798bdc18e1b5d5370efbadb))
* **cli:** keep project refresh errors readable in the target picker ([8382bb3](https://github.com/rstreamlabs/rstream-go/commit/8382bb38639adf99954d3248ca7bdbccb3cdbbe0))
* **cli:** verify Engine credentials without listing resources ([#216](https://github.com/rstreamlabs/rstream-go/issues/216)) ([8a09f30](https://github.com/rstreamlabs/rstream-go/commit/8a09f305b2cc818e9f488324d9370b92caa9d4fd))
* preserve caller deadlines on late Engine reads ([a052c65](https://github.com/rstreamlabs/rstream-go/commit/a052c65195ac98e673f675ba9588b4cb2c7510f6))
* read a tunnel by ID through Engine inventory ([97643a8](https://github.com/rstreamlabs/rstream-go/commit/97643a88e75bf23279ffa24eb8c73bc4439713c8))
* read the TURN allocation hint from the signed PAT header ([59612ef](https://github.com/rstreamlabs/rstream-go/commit/59612ef5634b79afd6c5caaf9a772f5f88737528))
* recognize relay allocation on scoped personal tokens ([51d17eb](https://github.com/rstreamlabs/rstream-go/commit/51d17eb883db36a688f8da3f0d93b3bb180b81a9))
* require explicit Engine confirmation when verifying an identity ([e272591](https://github.com/rstreamlabs/rstream-go/commit/e272591b6a6fe12af5f8ff742fe48816589ff6b1))
* use Go 1.27.5 and scan reachable SDK dependencies ([be53379](https://github.com/rstreamlabs/rstream-go/commit/be53379001b05708c1982a59aee552f3ca725555))

## [1.39.0](https://github.com/rstreamlabs/rstream-go/compare/v1.38.2...v1.39.0) (2026-12-06)


### Features

* **mcp:** embed shared Control plane contracts ([c221263](https://github.com/rstreamlabs/rstream-go/commit/c221263c8eb6dfe15d3cae9e5c580d70fe4d69cf))
* **mcp:** embed shared Control plane contracts ([65de461](https://github.com/rstreamlabs/rstream-go/commit/65de46118956367234a6e87f2c646c8b4d694cd2))
* **mcp:** expose API contracts and align TURN schemas ([69aff4d](https://github.com/rstreamlabs/rstream-go/commit/69aff4dbe7b7dce5524423ef02e14bf548c06272))


### Bug Fixes

* **mcp:** answer pings during concurrent tool calls and validate HTTP versions ([aa27751](https://github.com/rstreamlabs/rstream-go/commit/aa277513fed4883adf0c7b907f0866b268086816))

## [1.38.2](https://github.com/rstreamlabs/rstream-go/compare/v1.38.1...v1.38.2) (2026-11-29)


### Bug Fixes

* **examples:** fit nested QUIC packets in the datagram tunnel ([7d35f8d](https://github.com/rstreamlabs/rstream-go/commit/7d35f8db28897ef0b0a6196bcf0bc74f16e56b86))
* reconcile Docker tunnels after missed events and withdraw the last removed route ([#211](https://github.com/rstreamlabs/rstream-go/issues/211)) ([ac59803](https://github.com/rstreamlabs/rstream-go/commit/ac59803ca437a0916eb2b6d8592b4ca1d08e0049))
* join reconciler shutdown and bound discovery retries ([#210](https://github.com/rstreamlabs/rstream-go/issues/210)) ([e650cca](https://github.com/rstreamlabs/rstream-go/commit/e650cca34edd96c22d1d1e7d580e28c7bbc51e24))
* recover tunnels after transport and Docker discovery outages ([#209](https://github.com/rstreamlabs/rstream-go/issues/209)) ([770ed58](https://github.com/rstreamlabs/rstream-go/commit/770ed5817518f4d4f44166da33fb0460bef925fe))

## [1.38.1](https://github.com/rstreamlabs/rstream-go/compare/v1.38.0...v1.38.1) (2026-11-20)


### Bug Fixes

* **webtty:** resolve prepared endpoint identity before MCP validation ([9541bc3](https://github.com/rstreamlabs/rstream-go/commit/9541bc3ea16083d28de5e71c5e12f939dbf8f638))

## [1.38.0](https://github.com/rstreamlabs/rstream-go/compare/v1.37.0...v1.38.0) (2026-11-19)


### Features

* **auth:** support workspace caller identity in SDK and CLI validation ([a16ede0](https://github.com/rstreamlabs/rstream-go/commit/a16ede092bb5b193a63890dfc802d71169653aee))
* **cli:** enroll service device keys under their workspace token ([16aa7ba](https://github.com/rstreamlabs/rstream-go/commit/16aa7bafbf2f266d598d3705c80352cdac16d2b3))
* **cli:** negotiate owner-aware enrollment and preserve token identities ([a56d844](https://github.com/rstreamlabs/rstream-go/commit/a56d8448e382c56667b910644f9b0f442b51b639))
* **transport:** qualify the Go DTLS 1.3 samples ([c087f0d](https://github.com/rstreamlabs/rstream-go/commit/c087f0d8adebb99b9ed785ddabd9c39e79115cc0))


### Bug Fixes

* preserve explicit login rights and use server presets by default ([1ea09c6](https://github.com/rstreamlabs/rstream-go/commit/1ea09c6b38b5fae9f8240995d35da1b4146e8786))
* require Go 1.27.4 for the HTTP security patch ([6bf7874](https://github.com/rstreamlabs/rstream-go/commit/6bf787402dfde647085fa9ad4453e1e30bbab68c))
* **security:** require Go 1.27.4 for HTTP clients and servers ([22873d8](https://github.com/rstreamlabs/rstream-go/commit/22873d8b9216a794cc2ea8d950dbc4abf677dcf5))
* **transport:** qualify Go transport recovery with reviewed dependencies ([7b64123](https://github.com/rstreamlabs/rstream-go/commit/7b6412387b64f0be5ba26846b97ee91ca20d8b4b))

## [1.37.0](https://github.com/rstreamlabs/rstream-go/compare/v1.36.4...v1.37.0) (2026-11-06)


### Features

* **webtty:** add detached execution handles and confirmed process termination ([9401247](https://github.com/rstreamlabs/rstream-go/commit/940124707ea64415da9b603b9fa0aa40920e54f0))
* **webtty:** confirm managed execution identity and gate detached sessions ([5a93162](https://github.com/rstreamlabs/rstream-go/commit/5a931628f975a8c7cfed25da400bbb304e0ce5d5))
* **webtty:** start detached commands with orderly reader disconnect ([b0fd677](https://github.com/rstreamlabs/rstream-go/commit/b0fd677a65d60a68f6238cab6fa4788bddbb3e15))
* **webtty:** stop managed sessions through authorized CLI and MCP control ([ef23302](https://github.com/rstreamlabs/rstream-go/commit/ef2330245d8ec3c995f828d9b7c9b116799a04fb))


### Bug Fixes

* **files:** allow upload state outside the exported root ([#173](https://github.com/rstreamlabs/rstream-go/issues/173)) ([f2d12a2](https://github.com/rstreamlabs/rstream-go/commit/f2d12a2a02fd6b050e7d3819f6881f0643e5880f))
* **files:** coordinate new external journals in private state ([#177](https://github.com/rstreamlabs/rstream-go/issues/177)) ([f11c050](https://github.com/rstreamlabs/rstream-go/commit/f11c0502a19a3c76a9e90994d4701d52c50faf68))
* **filesystem:** return upload refusals before draining request bodies ([a8b8825](https://github.com/rstreamlabs/rstream-go/commit/a8b88253ae4aad9066f9b0fabf96f7b9e23e3dde))
* support private datagram self-dial on one QUIC connection ([#176](https://github.com/rstreamlabs/rstream-go/issues/176)) ([dafc303](https://github.com/rstreamlabs/rstream-go/commit/dafc303ce5e5b13f5b88965f5ed3431aa3607de6))
* **webtty:** forward CLI stdin and qualify native process results ([58eb455](https://github.com/rstreamlabs/rstream-go/commit/58eb4551aff05c09a453ae5b1980b51551a0d1a4))
* **webtty:** isolate WebTransport connections sharing an address ([9bd3ba2](https://github.com/rstreamlabs/rstream-go/commit/9bd3ba20ed452e0dbb8687ba40744cdf078917ec))
* **webtty:** preserve confirmed stop after reader cleanup ([95aa839](https://github.com/rstreamlabs/rstream-go/commit/95aa839dac1cc07f6134c0dbb25e42cb3c1d3725))
* **webtty:** preserve results for exited Darwin process groups ([1aa8fde](https://github.com/rstreamlabs/rstream-go/commit/1aa8fded610d6fb3d1708faecbf92d5f528c6641))
* **webtty:** preserve terminal modes in bounded JSON capture ([d2a5c8d](https://github.com/rstreamlabs/rstream-go/commit/d2a5c8d1744198ede34e67eefb967b2f53feedf6))
* **webtty:** preserve terminal modes in bounded JSON capture ([3407a43](https://github.com/rstreamlabs/rstream-go/commit/3407a43d44a65df68cb6fc54e9913e6784f82e41))
* **webtty:** recognize irreversible Darwin process exit during cleanup ([6f896de](https://github.com/rstreamlabs/rstream-go/commit/6f896dede774865f2b00279e6dc899db6482ed31))
* **webtty:** retain ordinary execution with legacy relay capabilities ([2dd6fc9](https://github.com/rstreamlabs/rstream-go/commit/2dd6fc9cd44d00b907d2584ae71715b4266044f0))

## [1.36.4](https://github.com/rstreamlabs/rstream-go/compare/v1.36.3...v1.36.4) (2026-10-23)


### Bug Fixes

* apply verified ICE URL snapshot patch to builds ([71dd8d1](https://github.com/rstreamlabs/rstream-go/commit/71dd8d1da7ea8c656217eb28f06f8c90f9ebd50c))
* apply verified ICE URL snapshot patch to builds ([8f807d7](https://github.com/rstreamlabs/rstream-go/commit/8f807d70319a14649c38d3a2f60499f0f9b53e4e))
* keep UI usable with restricted client and tunnel inventory ([891a8de](https://github.com/rstreamlabs/rstream-go/commit/891a8de253252e37146e7b57a3bafe44a11be783))
* keep UI usable with restricted inventory ([ea46c9f](https://github.com/rstreamlabs/rstream-go/commit/ea46c9f5af7aa733cb93d20c6a2e492bdbf1278d))
* preserve verified patch bytes on Windows ([5459ed9](https://github.com/rstreamlabs/rstream-go/commit/5459ed94fa4db61edc4d964aceb867a936de6774))
* **release:** resume interrupted package uploads without overwriting objects ([#167](https://github.com/rstreamlabs/rstream-go/issues/167)) ([8f9b498](https://github.com/rstreamlabs/rstream-go/commit/8f9b498f4d108863eeedcd4cde02e440d605dec8))

## [1.36.3](https://github.com/rstreamlabs/rstream-go/compare/v1.36.2...v1.36.3) (2026-10-23)


### Bug Fixes

* **release:** replace obsolete NuGet installation commands ([#165](https://github.com/rstreamlabs/rstream-go/issues/165)) ([1447681](https://github.com/rstreamlabs/rstream-go/commit/1447681151017e0a729e709634ea9bb0a36927d7))

## [1.36.2](https://github.com/rstreamlabs/rstream-go/compare/v1.36.1...v1.36.2) (2026-10-23)


### Bug Fixes

* bound connection setup and try alternate IP addresses ([#164](https://github.com/rstreamlabs/rstream-go/issues/164)) ([7e67fe2](https://github.com/rstreamlabs/rstream-go/commit/7e67fe2af37e014fd95433514c2c9879c8949f3f))
* **dns:** decouple destination family from resolver connectivity ([dd9f439](https://github.com/rstreamlabs/rstream-go/commit/dd9f439776e18f1626c7fa708b1e1b7bcba19f63))
* **dns:** separate destination family from resolver transport ([46f9d28](https://github.com/rstreamlabs/rstream-go/commit/46f9d286c29e6c05e9574b9fb55e09de7f04fb21))

## [1.36.1](https://github.com/rstreamlabs/rstream-go/compare/v1.36.0...v1.36.1) (2026-10-19)


### Bug Fixes

* **filesystem:** avoid hashing existence-only preconditions ([#160](https://github.com/rstreamlabs/rstream-go/issues/160)) ([0981a74](https://github.com/rstreamlabs/rstream-go/commit/0981a74607911e65d84a8837a1529847b44e92c2))

## [1.36.0](https://github.com/rstreamlabs/rstream-go/compare/v1.35.0...v1.36.0) (2026-10-18)


### Features

* **filesystem:** add conditional atomic uploads and durable receipts ([#158](https://github.com/rstreamlabs/rstream-go/issues/158)) ([a7e457e](https://github.com/rstreamlabs/rstream-go/commit/a7e457ee149adcbe939cd3f4b095f6fc04d9f19e))

## [1.34.1](https://github.com/rstreamlabs/rstream-go/compare/v1.34.0...v1.34.1) (2026-10-11)


### Bug Fixes

* **doctor:** report restricted health access as a warning ([d448c8b](https://github.com/rstreamlabs/rstream-go/commit/d448c8ba54c91776b77cf9179f4a36768e9f051b))
* **doctor:** report restricted health access as a warning ([5b577a8](https://github.com/rstreamlabs/rstream-go/commit/5b577a81fe469a0cf9c12a97c2a83af6ca70814c))

## [1.34.0](https://github.com/rstreamlabs/rstream-go/compare/v1.33.1...v1.34.0) (2026-10-10)


### Features

* **doctor:** expose reusable Go diagnostic API ([#149](https://github.com/rstreamlabs/rstream-go/issues/149)) ([1452575](https://github.com/rstreamlabs/rstream-go/commit/1452575d3fcef4fe30a2b76d53504eb85ded17bf))
* **files:** add writable WebDAV and optional browser UI ([#147](https://github.com/rstreamlabs/rstream-go/issues/147)) ([b6e4d65](https://github.com/rstreamlabs/rstream-go/commit/b6e4d6518327a12a0dc9ca86557d45970b2e7ad3))
* support Engine mTLS API discovery and managed TURN renewal ([e5c425e](https://github.com/rstreamlabs/rstream-go/commit/e5c425eea71fcb61dc2effb1b2d058b78973e036))
* support Engine mTLS API discovery and managed TURN renewal ([4697cef](https://github.com/rstreamlabs/rstream-go/commit/4697cefa5343e76e4bae8943d18ccfe18a688b79))


### Bug Fixes

* **ci:** use configured token for release certification ([a289395](https://github.com/rstreamlabs/rstream-go/commit/a289395f71b91180a0081be0bf45b102a750fdc0))
* **ci:** use configured token for release certification ([99b66a9](https://github.com/rstreamlabs/rstream-go/commit/99b66a9e989743ea9bdc1a9ac6ff8adde6f15bda))
* use patched Go and HTTP dependencies for the release ([818be8a](https://github.com/rstreamlabs/rstream-go/commit/818be8ac11922bb08e8ed211cedc9c88603324da))

## [1.33.1](https://github.com/rstreamlabs/rstream-go/compare/v1.33.0...v1.33.1) (2026-10-10)


### Bug Fixes

* **webtty:** support custom hostnames with `--host` / `server.host`, retain them across reconnects, and select the filesystem backend with YAML `filesystem.backend` ([#141](https://github.com/rstreamlabs/rstream-go/pull/141))
* **cli:** share strict configuration validation across CLI, YAML and Docker labels; preserve explicit overrides, align TLS options and IPv6 targets, and validate effective FIPS settings ([#141](https://github.com/rstreamlabs/rstream-go/pull/141))
* **ci:** keep regression checks aligned with CLI validation ([#142](https://github.com/rstreamlabs/rstream-go/issues/142)) ([72216e9](https://github.com/rstreamlabs/rstream-go/commit/72216e925ff5211940e9b48e73929ae917909ec6))

## [1.33.0](https://github.com/rstreamlabs/rstream-go/compare/v1.32.10...v1.33.0) (2026-10-09)


### Features

* **mtls:** support external executable signers in CLI and config ([b2177ef](https://github.com/rstreamlabs/rstream-go/commit/b2177ef227f3ebaf0b2dd4c48f1fecc7896fe897))


### Bug Fixes

* honor context cancellation during control handshake ([410706e](https://github.com/rstreamlabs/rstream-go/commit/410706ef94076e8588c3631505a1a9c568975fb5))
* honor context cancellation during control handshake ([37a8f97](https://github.com/rstreamlabs/rstream-go/commit/37a8f975a113147de473fcd6378c5541468e8cc9))

## [1.32.10](https://github.com/rstreamlabs/rstream-go/compare/v1.32.9...v1.32.10) (2026-09-28)


### Bug Fixes

* preserve WebTransport admission after stale client ([5e7697f](https://github.com/rstreamlabs/rstream-go/commit/5e7697fbf06fbce1f6851411e6b04aa8cdd9fc5a))

## [1.32.9](https://github.com/rstreamlabs/rstream-go/compare/v1.32.8...v1.32.9) (2026-09-28)


### Bug Fixes

* **webtty:** align shutdown across transports ([bec5d16](https://github.com/rstreamlabs/rstream-go/commit/bec5d16de8436beaa9a41b47243e2e60c48ef604))
* **webtty:** align shutdown across transports ([a51f9b4](https://github.com/rstreamlabs/rstream-go/commit/a51f9b418594eb467da0d4c43d68141fe6c0872e))

## [1.32.8](https://github.com/rstreamlabs/rstream-go/compare/v1.32.7...v1.32.8) (2026-09-28)


### Bug Fixes

* **webtty:** close WebTransport servers promptly ([1d4ffba](https://github.com/rstreamlabs/rstream-go/commit/1d4ffbaf3846c7292426e88c3261ca0760f4a5b8))

## [1.32.7](https://github.com/rstreamlabs/rstream-go/compare/v1.32.6...v1.32.7) (2026-09-27)


### Bug Fixes

* **files:** align and simplify CLI status ([3e029fc](https://github.com/rstreamlabs/rstream-go/commit/3e029fcb222b3077c4330a59a0c3f1dc2c002717))

## [1.32.6](https://github.com/rstreamlabs/rstream-go/compare/v1.32.5...v1.32.6) (2026-09-27)


### Bug Fixes

* **webtty:** treat remote code-zero stream close as clean ([022898e](https://github.com/rstreamlabs/rstream-go/commit/022898e0345c1a2eb7898780c2d956d6c5fc79ac))

## [1.32.5](https://github.com/rstreamlabs/rstream-go/compare/v1.32.4...v1.32.5) (2026-09-27)


### Bug Fixes

* **files:** harden concurrent activity reporting ([ffe154c](https://github.com/rstreamlabs/rstream-go/commit/ffe154c9c2cb2ddde73a786e128e6599767dd7a6))
* **files:** report transfers and project availability ([affe937](https://github.com/rstreamlabs/rstream-go/commit/affe937e708f1a770191eba1866c7beec20ddfe4))

## [1.32.4](https://github.com/rstreamlabs/rstream-go/compare/v1.32.3...v1.32.4) (2026-09-26)


### Bug Fixes

* **fips:** validate managed proxy transport delegate ([bcde628](https://github.com/rstreamlabs/rstream-go/commit/bcde628c434dad72c8f20db95a7c40d33b554616))

## [1.32.3](https://github.com/rstreamlabs/rstream-go/compare/v1.32.2...v1.32.3) (2026-09-26)


### Bug Fixes

* **webtty:** drain plain session close frames ([c2cd1f6](https://github.com/rstreamlabs/rstream-go/commit/c2cd1f69a033babee4636b4858453489d6501417))

## [1.32.2](https://github.com/rstreamlabs/rstream-go/compare/v1.32.1...v1.32.2) (2026-09-25)


### Bug Fixes

* **webtty:** enforce stream terminal ordering ([4abae81](https://github.com/rstreamlabs/rstream-go/commit/4abae8193915290cb4239ba00961c126040bd6ab))

## [1.32.1](https://github.com/rstreamlabs/rstream-go/compare/v1.32.0...v1.32.1) (2026-09-14)


### Bug Fixes

* **cli:** restore compact forward status output ([#113](https://github.com/rstreamlabs/rstream-go/issues/113)) ([53a74e9](https://github.com/rstreamlabs/rstream-go/commit/53a74e92dbff417489e6f61fdf794cfedce0c0a2))

## [1.32.0](https://github.com/rstreamlabs/rstream-go/compare/v1.31.0...v1.32.0) (2026-09-09)


### Features

* **files:** integrate file sharing with transport-aware WebTTY and FIPS policy ([9ed4aa7](https://github.com/rstreamlabs/rstream-go/commit/9ed4aa7adf9655f69638fad59f4a6f88cf7b8e26))


### Bug Fixes

* **files:** bound UDP writes during WebRTC negotiation ([b03110e](https://github.com/rstreamlabs/rstream-go/commit/b03110e25f4a4af9a0c5a980541afc06e3fbd5aa))
* **webtty:** accept approved enrollment key algorithms ([c12b152](https://github.com/rstreamlabs/rstream-go/commit/c12b1528b55356361d7da3fd069311ba5876ddd5))
* **webtty:** cancel Windows stdin reads without closing borrowed handles ([9e7d9d6](https://github.com/rstreamlabs/rstream-go/commit/9e7d9d6ba41eacda4d36c8f6502534b947de3c81))
* **webtty:** preserve approved suites when loading endpoint identities ([acee9ee](https://github.com/rstreamlabs/rstream-go/commit/acee9ee76e961feb92160853b0773143cc5e6d35))
* **webtty:** read Windows terminal geometry from its screen buffer ([22a9c9b](https://github.com/rstreamlabs/rstream-go/commit/22a9c9b593122fd4bf23b45532c763cf92d6a6d9))

## [1.31.0](https://github.com/rstreamlabs/rstream-go/compare/v1.30.0...v1.31.0) (2026-09-07)


### Features

* add FIPS QUIC client profile ([3d1ae7c](https://github.com/rstreamlabs/rstream-go/commit/3d1ae7c65219658e56ad207c6088e60d863fe7e6))
* add FIPS-compatible WebTTY profile ([e9d1a78](https://github.com/rstreamlabs/rstream-go/commit/e9d1a78657c6b229ceba76e11f0c1c58ac1a355f))
* add phase-one FIPS client profile ([1ac8820](https://github.com/rstreamlabs/rstream-go/commit/1ac88207bdd0a631384619af784a28913c467343))


### Bug Fixes

* enforce exact FIPS module identity ([f0dc4b0](https://github.com/rstreamlabs/rstream-go/commit/f0dc4b02e52fcce5299af9f7ca7fafeca9f2dd17))
* **fips:** satisfy strict profile static analysis ([51beac2](https://github.com/rstreamlabs/rstream-go/commit/51beac2241d7655e7c5f36bb0a1e3a637f8b6b41))
* **webtty:** apply default HTTPS port ([f0361d2](https://github.com/rstreamlabs/rstream-go/commit/f0361d2842e504aab5c2b7438a16bd01be0af92c))

## [1.30.0](https://github.com/rstreamlabs/rstream-go/compare/v1.29.3...v1.30.0) (2026-09-04)


### Features

* **release:** support verified promotion retries ([#97](https://github.com/rstreamlabs/rstream-go/issues/97)) ([ed48df0](https://github.com/rstreamlabs/rstream-go/commit/ed48df0a367cbe324513ece77d54354dc3c6e9f1))
* report forward transport provenance ([3af96d3](https://github.com/rstreamlabs/rstream-go/commit/3af96d31a5125fa99194b82a8b14ab1f679258d5))


### Bug Fixes

* **release:** add npm-only recovery scope ([#102](https://github.com/rstreamlabs/rstream-go/issues/102)) ([9bc3c99](https://github.com/rstreamlabs/rstream-go/commit/9bc3c996bae4b9757b77378b6629242d4e81fa99))
* **release:** allow gated draft verification ([#96](https://github.com/rstreamlabs/rstream-go/issues/96)) ([c93916e](https://github.com/rstreamlabs/rstream-go/commit/c93916e56792834ea58fb9a75517bdcadadea747))
* **release:** decouple npm promotion channel ([#101](https://github.com/rstreamlabs/rstream-go/issues/101)) ([24664ad](https://github.com/rstreamlabs/rstream-go/commit/24664ad0398dba1503258e7c4f5af82557e41d45))
* **release:** load promotion policy from main ([#95](https://github.com/rstreamlabs/rstream-go/issues/95)) ([649f947](https://github.com/rstreamlabs/rstream-go/commit/649f94725347a094a68feacab9a4df1c8663af60))
* **release:** resolve draft candidates from release list ([#93](https://github.com/rstreamlabs/rstream-go/issues/93)) ([24cf9a3](https://github.com/rstreamlabs/rstream-go/commit/24cf9a31e1223b8825d9b82f5c52bd721d0cfc35))
* **release:** select immutable OCI image reference ([13b7104](https://github.com/rstreamlabs/rstream-go/commit/13b710430aee91ccada9e9c123d1a2503655c924))
* **release:** select immutable OCI image reference ([0793498](https://github.com/rstreamlabs/rstream-go/commit/07934980f023eeab80764e16b646cd5cbdcdd353))
* **release:** trust promotion restore policy ([#99](https://github.com/rstreamlabs/rstream-go/issues/99)) ([cca385a](https://github.com/rstreamlabs/rstream-go/commit/cca385aca4ae50213b7ddc535616fe0eedfad9b2))
* **release:** verify nested candidate archives ([#98](https://github.com/rstreamlabs/rstream-go/issues/98)) ([66f894c](https://github.com/rstreamlabs/rstream-go/commit/66f894c33485b6b70a27e61b0ace2fd8fbfefd03))
* **webtty:** acknowledge sessions before streaming output ([ca4db0a](https://github.com/rstreamlabs/rstream-go/commit/ca4db0ab77a6a062ef8be7b9c1aa3cc920431491))

## [1.29.3](https://github.com/rstreamlabs/rstream-go/compare/v1.29.2...v1.29.3) (2026-08-26)


### Bug Fixes

* **release:** authenticate private npm checkout ([f06f50f](https://github.com/rstreamlabs/rstream-go/commit/f06f50f4c88a8911eda1bb91ac03a8502f869522))
* **release:** authenticate private npm checkout ([8486e28](https://github.com/rstreamlabs/rstream-go/commit/8486e28e18083c36863e1473461850f0719ff3a6))

## [1.29.2](https://github.com/rstreamlabs/rstream-go/compare/v1.29.1...v1.29.2) (2026-08-26)


### Bug Fixes

* **cli:** make doctor deep capability-aware ([#88](https://github.com/rstreamlabs/rstream-go/issues/88)) ([cd92a46](https://github.com/rstreamlabs/rstream-go/commit/cd92a46bfde6d7e509be22e90b9af90a057b475d))

## [1.29.1](https://github.com/rstreamlabs/rstream-go/compare/v1.29.0...v1.29.1) (2026-08-20)


### Bug Fixes

* **controlplane:** isolate transient connection state ([#80](https://github.com/rstreamlabs/rstream-go/issues/80)) ([24b7df7](https://github.com/rstreamlabs/rstream-go/commit/24b7df7994ae39a72334972b0e41e43b849a1066))

## [1.29.0](https://github.com/rstreamlabs/rstream-go/compare/v1.28.2...v1.29.0) (2026-08-18)


### Features

* **auth:** support bounded delegated token lifetimes ([91ae162](https://github.com/rstreamlabs/rstream-go/commit/91ae16293bcb06e59d4ae9d7ee0bb8ed1522166a))
* **auth:** support bounded delegated token lifetimes ([0da99c8](https://github.com/rstreamlabs/rstream-go/commit/0da99c8da56464e95f34c8f1eb2bd51789ceb4aa))


### Bug Fixes

* **release:** keep npm lockfile version aligned ([8ae1cb2](https://github.com/rstreamlabs/rstream-go/commit/8ae1cb219fedde7fe5f596fb8c521103bc520574))
* **release:** keep npm lockfile version aligned ([bd6263a](https://github.com/rstreamlabs/rstream-go/commit/bd6263ac26152714a65ac899338084fb804a323f))

## [1.28.2](https://github.com/rstreamlabs/rstream-go/compare/v1.28.1...v1.28.2) (2026-08-16)


### Bug Fixes

* **turn:** separate relay domain from authentication realm ([b3b29c3](https://github.com/rstreamlabs/rstream-go/commit/b3b29c3a481205884544d0ba0a899bb940805c77))

## [1.28.1](https://github.com/rstreamlabs/rstream-go/compare/v1.28.0...v1.28.1) (2026-08-15)


### Bug Fixes

* **cli:** reject unsupported raw datagram publication ([39b3f47](https://github.com/rstreamlabs/rstream-go/commit/39b3f47b4f1f382701e41d6b11a89844b0b399fa))

## [1.28.0](https://github.com/rstreamlabs/rstream-go/compare/v1.27.4...v1.28.0) (2026-08-15)


### Features

* **runtime:** negotiate bounded control liveness ([42745b2](https://github.com/rstreamlabs/rstream-go/commit/42745b2dc6cb236d9b1a1b2c2c93bd60d08b4358))


### Bug Fixes

* **runtime:** drain sessions across control reconnects ([3acccdc](https://github.com/rstreamlabs/rstream-go/commit/3acccdc3e1c6669c4bb2af700efef95e204d957e))
* **runtime:** preserve coalesced handshake payloads ([c62a8b0](https://github.com/rstreamlabs/rstream-go/commit/c62a8b0cd08534573833fd938c50c66cb6174bbb))
* **runtime:** publish tunnels atomically ([22297f9](https://github.com/rstreamlabs/rstream-go/commit/22297f936ec7a130ba71f6f386f21082f5477de3))

## [1.27.4](https://github.com/rstreamlabs/rstream-go/compare/v1.27.3...v1.27.4) (2026-08-14)


### Bug Fixes

* close and observe QUIC datagram channels ([2757269](https://github.com/rstreamlabs/rstream-go/commit/27572696affa42d2b2994537a133e583b042c6d6))
* **netcat:** preserve rstream stream semantics ([f4a8f64](https://github.com/rstreamlabs/rstream-go/commit/f4a8f64e55134355f1e5d7c961b9ab1c17509cf8))

## [1.27.3](https://github.com/rstreamlabs/rstream-go/compare/v1.27.2...v1.27.3) (2026-08-13)


### Bug Fixes

* **webtty:** publish remote close before stdin shutdown ([2d8df24](https://github.com/rstreamlabs/rstream-go/commit/2d8df24650e9c14a28957cecb6e7181926619645))
* **webtty:** tolerate remote close after stdin payload ([92e3e1b](https://github.com/rstreamlabs/rstream-go/commit/92e3e1b79f4654f0eca44e09013df0d1ac35b0d1))

## [1.27.2](https://github.com/rstreamlabs/rstream-go/compare/v1.27.1...v1.27.2) (2026-08-13)


### Bug Fixes

* require Codex reload after MCP verification ([9c93c1f](https://github.com/rstreamlabs/rstream-go/commit/9c93c1f1b6ac1f8e6619f958d36ef6b65b0cb942))

## [1.27.1](https://github.com/rstreamlabs/rstream-go/compare/v1.27.0...v1.27.1) (2026-08-13)


### Bug Fixes

* preserve API cancellation semantics ([f4cc743](https://github.com/rstreamlabs/rstream-go/commit/f4cc743d59b45358a78d2a4bbd9d018c7943ce01))

## [1.27.0](https://github.com/rstreamlabs/rstream-go/compare/v1.26.6...v1.27.0) (2026-08-12)


### Features

* **mcp:** align device and hosted contracts ([8bcda36](https://github.com/rstreamlabs/rstream-go/commit/8bcda36b5414bfb5c8670daa1fed2e9dec9e89e8))


### Bug Fixes

* **api:** retry transient read-only failures ([ba50846](https://github.com/rstreamlabs/rstream-go/commit/ba50846438548f231bc4a894d9a4574b1cf7bff8))
* **cli:** own concurrent runtime work ([76f662a](https://github.com/rstreamlabs/rstream-go/commit/76f662aa7e16c1994204924f2453c5b73b8084d8))
* **cli:** restore terminal after forward errors ([44c7c42](https://github.com/rstreamlabs/rstream-go/commit/44c7c4271c9b54c8d9d8bc9a0ae3768e0876b2a4))
* **codex:** harden MCP setup workflow ([208b91e](https://github.com/rstreamlabs/rstream-go/commit/208b91ebb7cb1d784c5a2d7a2d012d9b77d427b6))
* **codex:** satisfy staticcheck error style ([eb8e7d4](https://github.com/rstreamlabs/rstream-go/commit/eb8e7d460452b0458b8a4753c3a0a03ac376497c))
* **mcp:** bound concurrent stdio requests ([e1d4071](https://github.com/rstreamlabs/rstream-go/commit/e1d4071714c836b47cfd8f55753a60159d6b82c4))
* **mcp:** isolate explicit control plane contexts ([3e86fec](https://github.com/rstreamlabs/rstream-go/commit/3e86fec7be1c88feead68917d485263d236e6642))
* **run:** coalesce and jitter reconnect retries ([0c69ffb](https://github.com/rstreamlabs/rstream-go/commit/0c69ffb781f7026e7c2e85dcf2f2b756fd24eecb))
* **sdk:** make async lifecycles deterministic ([3fd96c5](https://github.com/rstreamlabs/rstream-go/commit/3fd96c50bc5deb0589a0d5b93d2b9529a8a9beb3))

## [1.26.6](https://github.com/rstreamlabs/rstream-go/compare/v1.26.5...v1.26.6) (2026-08-05)


### Bug Fixes

* **mcp:** publish CLI server metadata ([d279aad](https://github.com/rstreamlabs/rstream-go/commit/d279aaddff7f7bc5fc3d0814664ef7b0354ac2a3))

## [1.26.5](https://github.com/rstreamlabs/rstream-go/compare/v1.26.4...v1.26.5) (2026-08-03)


### Bug Fixes

* **module:** retract superseded documentation releases ([22d569d](https://github.com/rstreamlabs/rstream-go/commit/22d569d4776ccea1b9c15a561763ff2475f142b7))

## [1.26.4](https://github.com/rstreamlabs/rstream-go/compare/v1.26.3...v1.26.4) (2026-08-03)


### Bug Fixes

* **tunnel:** retry timed-out proxy connections ([7c2c65e](https://github.com/rstreamlabs/rstream-go/commit/7c2c65ecc0cd49b6cb356e54d9b3d7c0338b05d4))
* **webtty:** honor exec terminal flags ([2e133ba](https://github.com/rstreamlabs/rstream-go/commit/2e133ba7f95d54748cd7adf70fca5f6239df4525))

## [1.26.3](https://github.com/rstreamlabs/rstream-go/compare/v1.26.2...v1.26.3) (2026-08-03)


### Bug Fixes

* **tunnel:** prefer confirmed close result ([4825d2d](https://github.com/rstreamlabs/rstream-go/commit/4825d2d812fb50d82994ccb40e9979df6dcb70f5))
* **webtty:** validate login accounts at startup ([256891b](https://github.com/rstreamlabs/rstream-go/commit/256891b73fa38ea375daa2fc2f5811a3d70feafe))

## [1.26.2](https://github.com/rstreamlabs/rstream-go/compare/v1.26.1...v1.26.2) (2026-08-03)


### Bug Fixes

* **webtty:** provide administrative login environment ([5524669](https://github.com/rstreamlabs/rstream-go/commit/5524669248609f2f3dc7884ea3158863c4c7f03e))

## [1.26.1](https://github.com/rstreamlabs/rstream-go/compare/v1.26.0...v1.26.1) (2026-08-03)


### Bug Fixes

* **cli:** retry declarative resource conflicts ([f2ee08b](https://github.com/rstreamlabs/rstream-go/commit/f2ee08b4c42ca47466301fe8a7434e3efdf4084b))

## [1.26.0](https://github.com/rstreamlabs/rstream-go/compare/v1.25.1...v1.26.0) (2026-08-01)


### Features

* **cli:** expose project routing regions ([50401f7](https://github.com/rstreamlabs/rstream-go/commit/50401f7da140e15cca52c3c542f1eccd47f45336))
* **cli:** improve control plane and engine diagnostics ([7a790f6](https://github.com/rstreamlabs/rstream-go/commit/7a790f658aeb37ae82402ebaf226365a19c50206))
* **edge:** add region-aware stream routing ([8c9aa12](https://github.com/rstreamlabs/rstream-go/commit/8c9aa129123231af7b8095cf88a545e6d31115ce))
* **edge:** release region-aware routing and diagnostics ([820b0de](https://github.com/rstreamlabs/rstream-go/commit/820b0de157233ef87655c49c638e4ec357435bfc))
* **edge:** support direct ingress routing ([dcac846](https://github.com/rstreamlabs/rstream-go/commit/dcac84625f0932172881a6f34e800f5c6865f1ca))
* **projects:** add rename command ([5243d61](https://github.com/rstreamlabs/rstream-go/commit/5243d6153b7358ecb1ec519df40b5766c50be76a))


### Bug Fixes

* **ci:** pin the protobuf compiler ([e7ee58a](https://github.com/rstreamlabs/rstream-go/commit/e7ee58acf9dccdd1e22b5b41b0e32ea1489de9a3))
* **cli:** harden control plane workflows ([318b759](https://github.com/rstreamlabs/rstream-go/commit/318b759d47d0ba9be01325d019ebd9383de9920a))
* **edge:** complete managed WebTTY routing ([99ec020](https://github.com/rstreamlabs/rstream-go/commit/99ec02071a2fd5de59232819e503a94a98f84842))
* **reliability:** harden concurrent runtime paths ([2a68f9d](https://github.com/rstreamlabs/rstream-go/commit/2a68f9d0a85a7ad2ca651e0a52486a475bd4e100))

## [1.25.1](https://github.com/rstreamlabs/rstream-go/compare/v1.25.0...v1.25.1) (2026-07-18)


### Bug Fixes

* request write access for CLI project management ([4e7c0c9](https://github.com/rstreamlabs/rstream-go/commit/4e7c0c9b859e817ad95bdc93a85d2eb730ca7673))

## [1.25.0](https://github.com/rstreamlabs/rstream-go/compare/v1.24.2...v1.25.0) (2026-07-18)


### Features

* add interactive context and project switching ([3c1ee1e](https://github.com/rstreamlabs/rstream-go/commit/3c1ee1e5486f07ae9af56c1475f81b47b96d7da6))
* add published TCP tunnels ([47f8c8a](https://github.com/rstreamlabs/rstream-go/commit/47f8c8acdc43016f7feee2cf1df45a5a2c10baf6))


### Bug Fixes

* reconnect after closed QUIC transport ([4648d86](https://github.com/rstreamlabs/rstream-go/commit/4648d8604e381d61fcb1a095f893a62bd84f1559))

## [1.24.2](https://github.com/rstreamlabs/rstream-go/compare/v1.24.1...v1.24.2) (2026-07-12)


### Bug Fixes

* close netcat sessions on peer shutdown ([e1088ca](https://github.com/rstreamlabs/rstream-go/commit/e1088ca070a7a61b2e7e9b0d449032b909bd2de1))

## [1.24.1](https://github.com/rstreamlabs/rstream-go/compare/v1.24.0...v1.24.1) (2026-07-11)


### Bug Fixes

* clarify netcat datagram session lifecycle ([c40daff](https://github.com/rstreamlabs/rstream-go/commit/c40daff87728717ef22346f3708930803205aa88))

## [1.24.0](https://github.com/rstreamlabs/rstream-go/compare/v1.23.0...v1.24.0) (2026-07-11)


### Features

* add automatic transport selection and reliable datagrams ([2b6b1bd](https://github.com/rstreamlabs/rstream-go/commit/2b6b1bd8968b3bd47da796a65eaed546753572b8))

## [1.23.0](https://github.com/rstreamlabs/rstream-go/compare/v1.22.1...v1.23.0) (2026-06-25)


### Features

* add Claude Code MCP setup command ([78efdb0](https://github.com/rstreamlabs/rstream-go/commit/78efdb0d7cf288d0bbc54328dbe42e42884fbb29))
* add UDP and datagram netcat commands ([6bd6042](https://github.com/rstreamlabs/rstream-go/commit/6bd60428fce7767ccded12785e86136a98e7879b))

## [1.22.1](https://github.com/rstreamlabs/rstream-go/compare/v1.22.0...v1.22.1) (2026-06-24)


### Bug Fixes

* support WebTTY E2E cross builds on 32-bit targets ([#41](https://github.com/rstreamlabs/rstream-go/issues/41)) ([55be778](https://github.com/rstreamlabs/rstream-go/commit/55be77843d19e8714a4a0c588c6ffaf4a9a77b0a))

## [1.22.0](https://github.com/rstreamlabs/rstream-go/compare/v1.21.0...v1.22.0) (2026-06-24)


### Features

* add managed WebTTY workflows ([#39](https://github.com/rstreamlabs/rstream-go/issues/39)) ([d93b97a](https://github.com/rstreamlabs/rstream-go/commit/d93b97a49e512fc1b1b2e1252535bd19ab6bf378))

## [1.21.0](https://github.com/rstreamlabs/rstream-go/compare/v1.20.1...v1.21.0) (2026-06-02)


### Features

* add webhook-compatible event forwarding ([17f9ed5](https://github.com/rstreamlabs/rstream-go/commit/17f9ed5730a87b67ab1dd666461ca7cf92aef2a6))

## [1.20.1](https://github.com/rstreamlabs/rstream-go/compare/v1.20.0...v1.20.1) (2026-06-02)


### Bug Fixes

* install protoc for macos release builds ([57a60f1](https://github.com/rstreamlabs/rstream-go/commit/57a60f19ba12c5b6d3e0d4ff0fce127193afb653))

## [1.20.0](https://github.com/rstreamlabs/rstream-go/compare/v1.19.0...v1.20.0) (2026-06-02)


### Features

* add project webhook control plane APIs ([10649b5](https://github.com/rstreamlabs/rstream-go/commit/10649b544614a733ec7c5751cb0dad0feeb721e0))

## [1.19.0](https://github.com/rstreamlabs/rstream-go/compare/v1.18.0...v1.19.0) (2026-05-29)


### Features

* improve Codex MCP tunnel workflows ([95c0f12](https://github.com/rstreamlabs/rstream-go/commit/95c0f12aaf9c1ed96d795ff6ab27cd42b2746f47))

## [1.18.0](https://github.com/rstreamlabs/rstream-go/compare/v1.17.1...v1.18.0) (2026-05-26)


### Features

* add agent-native MCP and WebTTY filesystem tools ([fcc3a28](https://github.com/rstreamlabs/rstream-go/commit/fcc3a2865cba1c256df470e34ea2a4036af2ed21))

## [1.17.1](https://github.com/rstreamlabs/rstream-go/compare/v1.17.0...v1.17.1) (2026-05-23)


### Bug Fixes

* align runtime resource diagnostics ([7f9585e](https://github.com/rstreamlabs/rstream-go/commit/7f9585e6ddf72bed04b1ca592bd5418920cf2cb4))

## [1.17.0](https://github.com/rstreamlabs/rstream-go/compare/v1.16.2...v1.17.0) (2026-05-21)


### Features

* support proxy TLS configuration ([9e17de9](https://github.com/rstreamlabs/rstream-go/commit/9e17de9aae9d304cf7631b7dc6f746ac54a6a048))

## [1.16.2](https://github.com/rstreamlabs/rstream-go/compare/v1.16.1...v1.16.2) (2026-05-21)


### Bug Fixes

* make NuGet release deployment idempotent ([1b46702](https://github.com/rstreamlabs/rstream-go/commit/1b467021def675b0bf39b3441c78e5dea0dfac13))

## [1.16.1](https://github.com/rstreamlabs/rstream-go/compare/v1.16.0...v1.16.1) (2026-05-21)


### Bug Fixes

* harden native macOS release artifact installation ([3ddb43d](https://github.com/rstreamlabs/rstream-go/commit/3ddb43dec773a0e073695090825364230d53f722))

## [1.16.0](https://github.com/rstreamlabs/rstream-go/compare/v1.15.1...v1.16.0) (2026-05-21)


### Features

* add CONNECT UDP/IP and proxy transport support ([5fd2411](https://github.com/rstreamlabs/rstream-go/commit/5fd241162af90f4fdb8f645baaa27fb42534af06))
* support hardened credential storage ([6d194d2](https://github.com/rstreamlabs/rstream-go/commit/6d194d2a16e62a2511660076812f4e59e121b99e))


### Bug Fixes

* guard webtty open timer assignment ([101bde4](https://github.com/rstreamlabs/rstream-go/commit/101bde453ce99d641c42d9abf76b5e2cc9e16d22))

## [1.15.1](https://github.com/rstreamlabs/rstream-go/compare/v1.15.0...v1.15.1) (2026-05-16)


### Bug Fixes

* publish CLI release through trusted publishing ([2bca106](https://github.com/rstreamlabs/rstream-go/commit/2bca10601991d52257bbb7f41825c642b3a68587))

## [1.15.0](https://github.com/rstreamlabs/rstream-go/compare/v1.14.0...v1.15.0) (2026-05-14)


### Features

* add SCTP and SSE tunnel coverage ([a0fde77](https://github.com/rstreamlabs/rstream-go/commit/a0fde776383facece29e23109cdb8249d078bfd0))
* support mTLS agent auth and runtime permission suites ([87e3480](https://github.com/rstreamlabs/rstream-go/commit/87e348093a83d48a1e0491822677bc05cb8be8f7))


### Bug Fixes

* clarify mtls agent authentication limits ([229e26d](https://github.com/rstreamlabs/rstream-go/commit/229e26dd5ad9e82e7e6d3da3ff5d053d6afb0d30))
* harden go sdk runtime coverage ([ccef80b](https://github.com/rstreamlabs/rstream-go/commit/ccef80bb1bd259ad29bff31d4f5a1c2a962beeb7))

## [1.14.0](https://github.com/rstreamlabs/rstream-go/compare/v1.13.0...v1.14.0) (2026-05-01)


### Features

* add CLI automation diagnostics ([cb07d0e](https://github.com/rstreamlabs/rstream-go/commit/cb07d0e2f3f5efc0df6e5f9167adc3f3aca5e970))
* add OAuth device login flow ([35ed0a4](https://github.com/rstreamlabs/rstream-go/commit/35ed0a47464f73ffe77e5cd373c3bc4dd7b276a0))

## [1.13.0](https://github.com/rstreamlabs/rstream-go/compare/v1.12.0...v1.13.0) (2026-04-26)


### Features

* add stable domains and upstream TLS ([0caa069](https://github.com/rstreamlabs/rstream-go/commit/0caa06954cd2040ff0e041a374db47af5c28cfa2))

## [1.12.0](https://github.com/rstreamlabs/rstream-go/compare/v1.11.0...v1.12.0) (2026-04-23)


### Features

* add QUIC transport with datagram multiplexing and connection hardening ([af39821](https://github.com/rstreamlabs/rstream-go/commit/af39821d7c83958b15013e725ea4f0594a5fd265))
* support ECH-aware dialing and advanced DNS options ([c95d54c](https://github.com/rstreamlabs/rstream-go/commit/c95d54cf79f29ef9b345b0cfa33d521121afc523))

## [1.11.0](https://github.com/rstreamlabs/rstream-go/compare/v1.10.0...v1.11.0) (2026-04-20)


### Features

* add WebSocket H2C/H3 examples and end-to-end test suites ([8660da1](https://github.com/rstreamlabs/rstream-go/commit/8660da103d88194436219fdfff6d4237131d8dbf))

## [1.10.0](https://github.com/rstreamlabs/rstream-go/compare/v1.9.1...v1.10.0) (2026-04-01)


### Features

* add managed turn credentials support ([3ff3ff6](https://github.com/rstreamlabs/rstream-go/commit/3ff3ff6b4aa47dfe441bd9d44227b60d450c5932))

## [1.9.1](https://github.com/rstreamlabs/rstream-go/compare/v1.9.0...v1.9.1) (2026-03-27)


### Bug Fixes

* polish rstream ui terminal behavior ([3d659c1](https://github.com/rstreamlabs/rstream-go/commit/3d659c1b5a680fa7b88c2c5ca5d903f0d5a324a0))

## [1.9.0](https://github.com/rstreamlabs/rstream-go/compare/v1.8.0...v1.9.0) (2026-03-24)


### Features

* add webtty inventory and interactive ui ([2897ed9](https://github.com/rstreamlabs/rstream-go/commit/2897ed9dc2de26efb29649a9d848785743c48c5a))

## [1.8.0](https://github.com/rstreamlabs/rstream-go/compare/v1.7.2...v1.8.0) (2026-03-22)


### Features

* add filtered inventory and signaling APIs ([1ccf7b3](https://github.com/rstreamlabs/rstream-go/commit/1ccf7b3f2d462d36ae7ed50fd087d465c012f9a9))
* add netcat cli command ([06b32b3](https://github.com/rstreamlabs/rstream-go/commit/06b32b39fa5e94721e9a9c93c3d939fde5e7626b))
* support rstream transport in webtty cli ([f3e1364](https://github.com/rstreamlabs/rstream-go/commit/f3e13642e115e1dab7c8ffb63ea6ef367e97917e))


### Bug Fixes

* fix error parsing in HTTP responses ([7e221f7](https://github.com/rstreamlabs/rstream-go/commit/7e221f794d69dd7feef4b1813f4c48ce625c618a))
* restore windows netcat cross-build ([19b6621](https://github.com/rstreamlabs/rstream-go/commit/19b6621480609f97e2472d9189e32b08a1a55034))

## [1.7.2](https://github.com/rstreamlabs/rstream-go/compare/v1.7.1...v1.7.2) (2026-03-15)


### Bug Fixes

* fix webtty server on windows ([648ad22](https://github.com/rstreamlabs/rstream-go/commit/648ad22ac6d12490f9a5ecf86c0fe2423c9d6d04))

## [1.7.1](https://github.com/rstreamlabs/rstream-go/compare/v1.7.0...v1.7.1) (2026-03-11)


### Bug Fixes

* fix signature of binaries (macos) ([03a643f](https://github.com/rstreamlabs/rstream-go/commit/03a643fb161956ef40e8322b9de1debfb0dee693))

## [1.7.0](https://github.com/rstreamlabs/rstream-go/compare/v1.6.1...v1.7.0) (2026-03-10)


### Features

* add ad hoc signature on binaries (macos) ([d9f2c31](https://github.com/rstreamlabs/rstream-go/commit/d9f2c31d09cad7564bb63f17afb1c134689ce926))

## [1.6.1](https://github.com/rstreamlabs/rstream-go/compare/v1.6.0...v1.6.1) (2026-03-09)


### Bug Fixes

* fix agent name ([b44c771](https://github.com/rstreamlabs/rstream-go/commit/b44c771d4cc6fc0ebd548677411ffe908ecda3d7))

## [1.6.0](https://github.com/rstreamlabs/rstream-go/compare/v1.5.1...v1.6.0) (2026-03-05)


### Features

* add webtty client ([d7a76d3](https://github.com/rstreamlabs/rstream-go/commit/d7a76d3460eec51e5280387829bd561285bd84b9))


### Bug Fixes

* fix declarative tunnels yaml format ([9c328d6](https://github.com/rstreamlabs/rstream-go/commit/9c328d66c89e2732355c4f4c1003446a478f66cb))
* fix trusted-ips and geoip CLI args parsing ([19f0371](https://github.com/rstreamlabs/rstream-go/commit/19f03716921e7b506c2ee9c380434b59f24efcd5))

## [1.5.1](https://github.com/rstreamlabs/rstream-go/compare/v1.5.0...v1.5.1) (2026-02-18)


### Bug Fixes

* control plane api update ([d6febd8](https://github.com/rstreamlabs/rstream-go/commit/d6febd8c1347d917c6f1b39d81378225c7199e6e))

## [1.5.0](https://github.com/rstreamlabs/rstream-go/compare/v1.4.0...v1.5.0) (2026-02-15)


### Features

* browser based login workflow ([bef8933](https://github.com/rstreamlabs/rstream-go/commit/bef89336762330678459ab90855131dd1d00f200))

## [1.4.0](https://github.com/rstreamlabs/rstream-go/compare/v1.3.2...v1.4.0) (2026-02-12)


### Features

* rstrm protocol 1.4 (error codes) ([5e4a243](https://github.com/rstreamlabs/rstream-go/commit/5e4a24349045c9086df36ae12397f5daa11f9220))

## [1.3.2](https://github.com/rstreamlabs/rstream-go/compare/v1.3.1...v1.3.2) (2026-02-11)


### Bug Fixes

* fix client details / labels ([be8de3d](https://github.com/rstreamlabs/rstream-go/commit/be8de3dabe833452cb51f3bb8626074295e03eff))

## [1.3.1](https://github.com/rstreamlabs/rstream-go/compare/v1.3.0...v1.3.1) (2026-02-11)


### Bug Fixes

* fix CI (npm publish) ([9f1738f](https://github.com/rstreamlabs/rstream-go/commit/9f1738f9a7d48a482bf690a4bfa04709c39b37ed))

## [1.3.0](https://github.com/rstreamlabs/rstream-go/compare/v1.2.0...v1.3.0) (2026-02-11)


### Features

* add login, logout, project, context, run cmds ([44d427a](https://github.com/rstreamlabs/rstream-go/commit/44d427a74a311276cdc4a298f78a55c680c9247f))
* rstrm protocol 1.3 ([381a0b6](https://github.com/rstreamlabs/rstream-go/commit/381a0b6ae16410301db3acf42cfa7ad8a0c9f4fe))

## [1.2.0](https://github.com/rstreamlabs/rstream-go/compare/v1.1.0...v1.2.0) (2025-09-12)


### Features

* add events cmd ([71846d7](https://github.com/rstreamlabs/rstream-go/commit/71846d72a5612f477d325dea1bd5a07ff02e54fd))
* add forward cmd ([cfc0511](https://github.com/rstreamlabs/rstream-go/commit/cfc05116250820499c80d3eb06a0a1397eb5caab))
* add login, logout cmds ([eeb5271](https://github.com/rstreamlabs/rstream-go/commit/eeb5271a7736a6b7581b523a2f24c092d4d609b0))
* add tunnels cmd ([227b870](https://github.com/rstreamlabs/rstream-go/commit/227b870dce27633621e6546607097314b41d378a))
* update datagram interface, add dtls compatibility, remove listener ([22ec1ae](https://github.com/rstreamlabs/rstream-go/commit/22ec1ae30203c060b21a6510e3bbd3959f37841e))

## [1.1.0](https://github.com/rstreamlabs/rstream-go/compare/v1.0.0...v1.1.0) (2025-05-30)


### Features

* trigger CI ([01d330e](https://github.com/rstreamlabs/rstream-go/commit/01d330e817afa981bc7f7b7882580839715a5ba6))

## 1.0.0 (2025-05-28)


### ⚠ BREAKING CHANGES

* initial commit

### Features

* initial commit ([719319b](https://github.com/rstreamlabs/rstream-go/commit/719319b45af25c820674a38e6e587f0bf401f9c1))
