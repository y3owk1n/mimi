# Changelog

## [0.25.0](https://github.com/y3owk1n/mimi/compare/v0.24.0...v0.25.0) (2027-01-02)


### Features

* **action:** show or hide an app on every space with toggle_app ([#587](https://github.com/y3owk1n/mimi/issues/587)) ([327b5c4](https://github.com/y3owk1n/mimi/commit/327b5c46ab8b6b8004505c49806dbab71bf4e16b))
* **tiling:** keep layouts and floating windows when mimi restarts ([#584](https://github.com/y3owk1n/mimi/issues/584)) ([bba2410](https://github.com/y3owk1n/mimi/commit/bba241063913803b4a0f328f35e6336a558d3b32))
* **tiling:** limit the width of a window tiled alone ([#586](https://github.com/y3owk1n/mimi/issues/586)) ([884affa](https://github.com/y3owk1n/mimi/commit/884affae163f21ded22a3b0502d6cd39b96cd97d))


### Bug Fixes

* **border:** keep an inside border off the sheets of its window ([#583](https://github.com/y3owk1n/mimi/issues/583)) ([e487fe7](https://github.com/y3owk1n/mimi/commit/e487fe72d3010210dcbd402529f2536516e7b6f9))
* **focus,border:** reach picture in picture and modal windows ([#578](https://github.com/y3owk1n/mimi/issues/578)) ([1671ef1](https://github.com/y3owk1n/mimi/commit/1671ef11aebd7470baded04967ce415fb0467474))
* **mouse:** follow the pointer while the Dock is visible ([#581](https://github.com/y3owk1n/mimi/issues/581)) ([b2acda2](https://github.com/y3owk1n/mimi/commit/b2acda238a3eb376f0bd20c2f78b29f5fee4c638))
* **mouse:** keep a small window in front when the pointer leaves it ([#580](https://github.com/y3owk1n/mimi/issues/580)) ([e70439d](https://github.com/y3owk1n/mimi/commit/e70439d24a048f5f3d1f7014a1659afc78a42e09))
* **tiling:** keep a terminal in place when you drag its bottom edge ([#588](https://github.com/y3owk1n/mimi/issues/588)) ([d8a4d1a](https://github.com/y3owk1n/mimi/commit/d8a4d1a45e2768feef91fe7e7b1e7f47bbe39c78))
* **tiling:** keep the arrangement of a display that reconnects ([#585](https://github.com/y3owk1n/mimi/issues/585)) ([e22ce46](https://github.com/y3owk1n/mimi/commit/e22ce4648ad743cb8ea332b0bc5a9125b950ba7b))

## [0.24.0](https://github.com/y3owk1n/mimi/compare/v0.23.1...v0.24.0) (2026-12-28)


### Features

* **action,tiling:** move, maximize and float a window with one hotkey, tiled or not ([#527](https://github.com/y3owk1n/mimi/issues/527)) ([8719237](https://github.com/y3owk1n/mimi/commit/87192377f26624f6d9d40d4a3d9a6425b7f77462))
* **action:** reach floating windows with focus_window floating ([#568](https://github.com/y3owk1n/mimi/issues/568)) ([e3dfff3](https://github.com/y3owk1n/mimi/commit/e3dfff3830e70775e23f0303db321b3003ec86cf))
* **border,tiling:** set one accent color, and follow Increase Contrast ([#531](https://github.com/y3owk1n/mimi/issues/531)) ([fad21bd](https://github.com/y3owk1n/mimi/commit/fad21bd69bd35bab0a6d5ac4e81327f0ba040a2d))
* **border,tiling:** use the system accent colour by default ([#512](https://github.com/y3owk1n/mimi/issues/512)) ([f67c234](https://github.com/y3owk1n/mimi/commit/f67c234afdf3d8481560c31e85216739c9bd6ca8))
* **cli:** complete what each command takes with Tab ([#548](https://github.com/y3owk1n/mimi/issues/548)) ([095d94d](https://github.com/y3owk1n/mimi/commit/095d94dfd04fe03bbfc820f0a85067d8a84fa00d))
* **cli:** print a doctor report for bug reports, and try layouts with more windows ([#570](https://github.com/y3owk1n/mimi/issues/570)) ([dc2e2eb](https://github.com/y3owk1n/mimi/commit/dc2e2eb00010a8962644f82c5ee86799a89c3066))
* **config:** name the hook and the menu bar key after spaces, not workspaces ([#533](https://github.com/y3owk1n/mimi/issues/533)) ([b01bf14](https://github.com/y3owk1n/mimi/commit/b01bf142891c55976bdcb47fcd6586a2fec5d9fd))
* give Mimi.app an icon ([#507](https://github.com/y3owk1n/mimi/issues/507)) ([36a8b37](https://github.com/y3owk1n/mimi/commit/36a8b3776c303805fd7bc748dbbc85d83779db85))
* **hooks:** run a hook when tiling is paused or resumed ([#541](https://github.com/y3owk1n/mimi/issues/541)) ([90d1429](https://github.com/y3owk1n/mimi/commit/90d1429516abbb78727ca71fd70c1fca1cc32c74))
* **systray:** add About, Open Config and shortcuts to the menu ([#506](https://github.com/y3owk1n/mimi/issues/506)) ([8c5b20e](https://github.com/y3owk1n/mimi/commit/8c5b20efbf9008aaa86791ca0142c103eea2eff7))
* **systray:** dim the menu bar title while tiling is paused ([#539](https://github.com/y3owk1n/mimi/issues/539)) ([7a94be0](https://github.com/y3owk1n/mimi/commit/7a94be056873eb45549a77569143773e2db9dafe))
* **systray:** open the tiling guide from the Help menu ([#550](https://github.com/y3owk1n/mimi/issues/550)) ([a488c64](https://github.com/y3owk1n/mimi/commit/a488c6471c7df69e0c03210d3063b6b131bb3139))
* **systray:** show when a layout is broken, and why ([#543](https://github.com/y3owk1n/mimi/issues/543)) ([216883b](https://github.com/y3owk1n/mimi/commit/216883be71c46375c95554348afa1f73da10a3d0))
* **systray:** turn tiling on and off from the menu bar ([#530](https://github.com/y3owk1n/mimi/issues/530)) ([8cb8e46](https://github.com/y3owk1n/mimi/commit/8cb8e46da0f087fcb58e807c08bc21d20b884ce0))
* **tiling:** blur and fade the drop zone ([#513](https://github.com/y3owk1n/mimi/issues/513)) ([2c12ae7](https://github.com/y3owk1n/mimi/commit/2c12ae7b4aa62d9a542e21579ea0c95c8c21aee2))
* **tiling:** copy the example layouts with mimi tiling init ([#529](https://github.com/y3owk1n/mimi/issues/529)) ([49320c1](https://github.com/y3owk1n/mimi/commit/49320c1c8579e0f4544fcf34513d2068fe95c79b))
* **tiling:** follow the Reduce Motion setting ([#505](https://github.com/y3owk1n/mimi/issues/505)) ([f84d525](https://github.com/y3owk1n/mimi/commit/f84d525deac87c4be8d72d5274a38275f39d552b))
* **tiling:** pause tiling and work the tab bar from the keyboard ([#528](https://github.com/y3owk1n/mimi/issues/528)) ([9cf0c4b](https://github.com/y3owk1n/mimi/commit/9cf0c4bd357a25d191a97f1003d7c8f4df4f23b9))
* **tiling:** round the drop zone like the window you drag ([#511](https://github.com/y3owk1n/mimi/issues/511)) ([dfbf1ff](https://github.com/y3owk1n/mimi/commit/dfbf1ffffe753470df1e3d2f4fac44dc90c85657))
* **tiling:** say which windows are tiled, floating or stacked ([#538](https://github.com/y3owk1n/mimi/issues/538)) ([02d7ca5](https://github.com/y3owk1n/mimi/commit/02d7ca55fdaad52f5c953fe6637295cd77fec69c))
* **tiling:** show stacked windows as a native tab bar ([#523](https://github.com/y3owk1n/mimi/issues/523)) ([c3c0bda](https://github.com/y3owk1n/mimi/commit/c3c0bdaeaf7badc2b8837ad7078de737d8c322e2))
* **tiling:** switch a space to another layout from the menu or a command ([#547](https://github.com/y3owk1n/mimi/issues/547)) ([e35ef65](https://github.com/y3owk1n/mimi/commit/e35ef65733d1aa4081062f9e8baec41ff6cf7114))
* **tiling:** tile a dragged window and show stacks by default ([#532](https://github.com/y3owk1n/mimi/issues/532)) ([f954170](https://github.com/y3owk1n/mimi/commit/f954170b69221e8f179fb2a858876e195f4eb731))


### Bug Fixes

* **action:** answer the window and minimized queries while an app is not responding ([#520](https://github.com/y3owk1n/mimi/issues/520)) ([3a87140](https://github.com/y3owk1n/mimi/commit/3a87140d03b9a7890ec87a2a29c74733c66affc9))
* **action:** answer the windows query while an app is not responding ([#516](https://github.com/y3owk1n/mimi/issues/516)) ([90f0d35](https://github.com/y3owk1n/mimi/commit/90f0d35a8bd4505bc4451fd85e2c550e502ad956))
* **action:** ask how to resize when resize_window gets no preset or flag ([#557](https://github.com/y3owk1n/mimi/issues/557)) ([5f40904](https://github.com/y3owk1n/mimi/commit/5f409048defe7fbfac9516a897c58329d0f4cba1))
* **action:** keep focus commands fast while an app is not responding ([#519](https://github.com/y3owk1n/mimi/issues/519)) ([3dc7d86](https://github.com/y3owk1n/mimi/commit/3dc7d86f7736f1619826b4748d108349d4f2bf37))
* **action:** move windows without waiting for an app that is not responding ([#521](https://github.com/y3owk1n/mimi/issues/521)) ([8ae1f3f](https://github.com/y3owk1n/mimi/commit/8ae1f3f6e79c06a72a1778d56bb9b7e49fec2148))
* **action:** put a slow window back at its earlier size ([#563](https://github.com/y3owk1n/mimi/issues/563)) ([d7c17a2](https://github.com/y3owk1n/mimi/commit/d7c17a2546c22e532eb6daf231c046d2deafd5b8))
* **border:** move the border at once while another app is busy ([#518](https://github.com/y3owk1n/mimi/issues/518)) ([cf55e21](https://github.com/y3owk1n/mimi/commit/cf55e2121597d4c66990695ef47a0da38f104b13))
* **cli:** answer with the direction, display and features asked for ([#526](https://github.com/y3owk1n/mimi/issues/526)) ([9997134](https://github.com/y3owk1n/mimi/commit/99971342e9e1291f47578f5d5c1b0003ce6556c5))
* **cli:** keep layouts in a linked directory when tiling init is forced ([#535](https://github.com/y3owk1n/mimi/issues/535)) ([b65bc3f](https://github.com/y3owk1n/mimi/commit/b65bc3f758ae54576f8ee2d4d2e2300fd952fb21))
* **cli:** list each focus_window direction once in the help ([#540](https://github.com/y3owk1n/mimi/issues/540)) ([9c44e72](https://github.com/y3owk1n/mimi/commit/9c44e72e569bc4901f390982554d41ad49256db0))
* **cli:** name the command a mistyped one was close to ([#544](https://github.com/y3owk1n/mimi/issues/544)) ([8f5f55b](https://github.com/y3owk1n/mimi/commit/8f5f55b01ea21cab4ac30b51c4f2b69c80e01395))
* **cli:** print tiling setup lines that fit the config you have ([#551](https://github.com/y3owk1n/mimi/issues/551)) ([6eaf70e](https://github.com/y3owk1n/mimi/commit/6eaf70eab64bbf92311278fe7e7e1ef55532b11e))
* **cli:** say when another installer's login job runs mimi ([#556](https://github.com/y3owk1n/mimi/issues/556)) ([0be08e1](https://github.com/y3owk1n/mimi/commit/0be08e181ac42cb6ee599887ee3b88d305c8b74f))
* **permissions:** keep the menu bar item when mimi starts itself after Accessibility is allowed ([#558](https://github.com/y3owk1n/mimi/issues/558)) ([8da5705](https://github.com/y3owk1n/mimi/commit/8da5705f8aa0922cb2c14c16a807b53e4b49e2c9))
* **permissions:** say why mimi needs Accessibility ([#508](https://github.com/y3owk1n/mimi/issues/508)) ([afebe72](https://github.com/y3owk1n/mimi/commit/afebe7217dcb22f2b3c009da5fbb028977998c3f))
* **permissions:** start by itself once Accessibility is allowed ([#537](https://github.com/y3owk1n/mimi/issues/537)) ([ce6cb45](https://github.com/y3owk1n/mimi/commit/ce6cb4556c8c87e366990354eb6e8ceb4dcc3295))
* **permissions:** stop a source build from removing Mimi.app's permission ([#499](https://github.com/y3owk1n/mimi/issues/499)) ([2e20649](https://github.com/y3owk1n/mimi/commit/2e20649634527820b9dfa6d1ecdf9e3d5df0788b))
* **permissions:** stop reporting a Choose Apps grant as full access on macOS 27.3 ([#497](https://github.com/y3owk1n/mimi/issues/497)) ([0233d77](https://github.com/y3owk1n/mimi/commit/0233d77ae34ff349b352d4e9757d1d7202b3ec1b))
* **space,cli:** name the trackpad setting that stops space switching on macOS 27 ([#500](https://github.com/y3owk1n/mimi/issues/500)) ([e4fa56c](https://github.com/y3owk1n/mimi/commit/e4fa56cb4fd3537714ebe985a54aaffb1eb24025))
* **space:** move a window while the pointer is on another display ([#502](https://github.com/y3owk1n/mimi/issues/502)) ([884115d](https://github.com/y3owk1n/mimi/commit/884115dd08dc2de8b6dfdad92bb615622f660456))
* **space:** stop a space switch flashing part of the old space on macOS 27 ([#503](https://github.com/y3owk1n/mimi/issues/503)) ([2b8568c](https://github.com/y3owk1n/mimi/commit/2b8568c5fb3e46da6c10c58aaf52b52426ba535a))
* **space:** switch spaces while a window is being dragged ([#501](https://github.com/y3owk1n/mimi/issues/501)) ([fe6f03c](https://github.com/y3owk1n/mimi/commit/fe6f03c800719b8e50d0993508e3ad994982d278))
* **space:** work with Displays have separate Spaces turned off ([#575](https://github.com/y3owk1n/mimi/issues/575)) ([9b85ab4](https://github.com/y3owk1n/mimi/commit/9b85ab4bbfb2331391904cba2688fcbb59cd98a8))
* **systray:** keep mimi from coming back after Quit Mimi ([#549](https://github.com/y3owk1n/mimi/issues/549)) ([862acc0](https://github.com/y3owk1n/mimi/commit/862acc010cb11376695160025698375d95c1cb97))
* **systray:** name the layout when no tiled window is in front ([#552](https://github.com/y3owk1n/mimi/issues/552)) ([2092ff9](https://github.com/y3owk1n/mimi/commit/2092ff9725ed0780197fe3c6a3c11eaaeae6646f))
* **systray:** open the menu at once while the config reloads ([#536](https://github.com/y3owk1n/mimi/issues/536)) ([0ee4721](https://github.com/y3owk1n/mimi/commit/0ee472138ee2a5b00077adbb6d57594e3b8b8d71))
* **systray:** say which line of the config is wrong after a failed reload ([#555](https://github.com/y3owk1n/mimi/issues/555)) ([79454d3](https://github.com/y3owk1n/mimi/commit/79454d309a74c0b972d271780fff39cb51d8c9d5))
* **systray:** show a warning sign when a config does not load ([#546](https://github.com/y3owk1n/mimi/issues/546)) ([108c45f](https://github.com/y3owk1n/mimi/commit/108c45f4cf5c424844fd0d896e69a05742ee27bb))
* **tiling:** give windows their smallest size in every shipped layout ([#567](https://github.com/y3owk1n/mimi/issues/567)) ([b64cb34](https://github.com/y3owk1n/mimi/commit/b64cb34b9a1bcdbe90c0e50d9d7ac22432b9e321))
* **tiling:** keep a floating window floating when you switch to another layout ([#559](https://github.com/y3owk1n/mimi/issues/559)) ([2d499af](https://github.com/y3owk1n/mimi/commit/2d499afc9983a764d6d2012d1fd32ace088ab915))
* **tiling:** keep tiling while an app is not responding ([#515](https://github.com/y3owk1n/mimi/issues/515)) ([bd5a184](https://github.com/y3owk1n/mimi/commit/bd5a184cbab8b33ed82bd6e067042345df5b0d5d))
* **tiling:** lay out a window that an app closes and reopens at once ([#517](https://github.com/y3owk1n/mimi/issues/517)) ([8f30dbf](https://github.com/y3owk1n/mimi/commit/8f30dbfadb002af1d101f78c04119c4d4f9b2609))
* **tiling:** read the smallest size of a window from macOS ([#566](https://github.com/y3owk1n/mimi/issues/566)) ([5a5aad1](https://github.com/y3owk1n/mimi/commit/5a5aad128aa5953f4758d3fe10fc6eeb29f7fcaa))
* **tiling:** remove the tab bar when the last windows of a space close ([#564](https://github.com/y3owk1n/mimi/issues/564)) ([ce21ac0](https://github.com/y3owk1n/mimi/commit/ce21ac0cdfe475d7260a26410f2fc541a96ef391))
* **tiling:** round stack cards like the window in front ([#510](https://github.com/y3owk1n/mimi/issues/510)) ([db4bc1f](https://github.com/y3owk1n/mimi/commit/db4bc1fd6bbd657ebf7c222e903eccf1f1890a16))
* **tiling:** run a failing layout once per event, and log it ([#542](https://github.com/y3owk1n/mimi/issues/542)) ([851493e](https://github.com/y3owk1n/mimi/commit/851493e8439d024d9cb6a8800275b4eb9d53861e))
* **tiling:** run an edited layout when you reload the config ([#560](https://github.com/y3owk1n/mimi/issues/560)) ([80f5f78](https://github.com/y3owk1n/mimi/commit/80f5f78c534772fbc6a07b95902267fa87e786f9))
* **tiling:** show the drop zone only for the window being dragged ([#514](https://github.com/y3owk1n/mimi/issues/514)) ([017a7a6](https://github.com/y3owk1n/mimi/commit/017a7a6c4bdeb6d6b5bb781a718c5f8c4fcd4aa9))
* **tiling:** stop pulling a window back while you drag it ([#524](https://github.com/y3owk1n/mimi/issues/524)) ([3c32c22](https://github.com/y3owk1n/mimi/commit/3c32c22abd5883600aa7d425ffecc18445fa41e8))


### Performance Improvements

* **cli:** answer queries through the running daemon ([#504](https://github.com/y3owk1n/mimi/issues/504)) ([96844e1](https://github.com/y3owk1n/mimi/commit/96844e1c342cc2510364bb7bdc7c89a1c2faf1be))


### Documentation

* **cli:** group the commands in the help, and say where to start ([#545](https://github.com/y3owk1n/mimi/issues/545)) ([902809b](https://github.com/y3owk1n/mimi/commit/902809b11190e587c967761f6e700c18700c20b8))
* **cli:** show how to bring the terminal forward when a coding agent waits ([#574](https://github.com/y3owk1n/mimi/issues/574)) ([1c9dea3](https://github.com/y3owk1n/mimi/commit/1c9dea371f77f4d2238a4242a052759ddcb626a7))
* **readme:** add the mimi icon ([#509](https://github.com/y3owk1n/mimi/issues/509)) ([b5d2602](https://github.com/y3owk1n/mimi/commit/b5d2602a94d6d15ff7b090d5e27c7b44951d5060))
* rewrite the README and user docs around what you want to do ([#561](https://github.com/y3owk1n/mimi/issues/561)) ([2245b2a](https://github.com/y3owk1n/mimi/commit/2245b2a313266d9cb6dafa8ed1d35a7f7549578b))
* show what mimi does with screenshots and short clips ([#565](https://github.com/y3owk1n/mimi/issues/565)) ([8dca419](https://github.com/y3owk1n/mimi/commit/8dca419aca6bad97ac04f02b367a196b6e240695))
* **skills:** add a skill that arranges open windows ([#573](https://github.com/y3owk1n/mimi/issues/573)) ([6946e40](https://github.com/y3owk1n/mimi/commit/6946e40f3e5dde793733a24414b6f1849cd023b6))
* **skills:** add a troubleshooting skill and make the others work without a checkout ([#572](https://github.com/y3owk1n/mimi/issues/572)) ([fcec719](https://github.com/y3owk1n/mimi/commit/fcec719571b99b3dd0be7056fb9ee4afec1766d4))
* **tiling:** do not have the setup skill add a second tiling section ([#554](https://github.com/y3owk1n/mimi/issues/554)) ([1cd9c11](https://github.com/y3owk1n/mimi/commit/1cd9c119e1892e47d9d3e2f31a34cc17ee210e12))
* update the contributor docs and keep each fact in one place ([#562](https://github.com/y3owk1n/mimi/issues/562)) ([7e946c7](https://github.com/y3owk1n/mimi/commit/7e946c7e01435366e8d5b9c6bc9331ad1087a170))

## [0.23.1](https://github.com/y3owk1n/mimi/compare/v0.23.0...v0.23.1) (2026-12-24)


### Bug Fixes

* **action:** keep a window where resize_window and move_window_to_display put it ([#490](https://github.com/y3owk1n/mimi/issues/490)) ([4f38cd9](https://github.com/y3owk1n/mimi/commit/4f38cd9955e33a4bc07d05502ab8a7397dc70106))
* **action:** move a window parked past the screen edge to another display ([#493](https://github.com/y3owk1n/mimi/issues/493)) ([123fef9](https://github.com/y3owk1n/mimi/commit/123fef9b8070a56a759b509361af6726c59bf8d7))
* **action:** place windows correctly with a display above the main one ([#481](https://github.com/y3owk1n/mimi/issues/481)) ([770c747](https://github.com/y3owk1n/mimi/commit/770c747284d618ae5a6c4312860e45aa16f82024))
* **cli:** wait for the service to unload in services stop and uninstall ([#488](https://github.com/y3owk1n/mimi/issues/488)) ([be3e6f1](https://github.com/y3owk1n/mimi/commit/be3e6f1aff6b797ad81c0e2f92720722a1893833))
* **daemon:** warn that window placement rules are off without Accessibility ([#489](https://github.com/y3owk1n/mimi/issues/489)) ([26df1da](https://github.com/y3owk1n/mimi/commit/26df1daf23388c6a25af5e3ac6065bad56808cfb))
* **dropzone:** draw the drop zone in the right place on other displays ([#480](https://github.com/y3owk1n/mimi/issues/480)) ([09e1966](https://github.com/y3owk1n/mimi/commit/09e1966b273781c22396ca3f44ffe7730256a542))
* **systray:** keep the plain title when the space number is off ([#477](https://github.com/y3owk1n/mimi/issues/477)) ([918a0da](https://github.com/y3owk1n/mimi/commit/918a0da4b3f5ee9004ba0401536992c342d23b8a))
* **tiling:** keep a layout running after it logs more than 4 KB ([#476](https://github.com/y3owk1n/mimi/issues/476)) ([432a2e0](https://github.com/y3owk1n/mimi/commit/432a2e0f2e545e9e328a893406e129cc29b258b0))
* **tiling:** run preview and relayout when only [[tiling.layouts]] is set ([#478](https://github.com/y3owk1n/mimi/issues/478)) ([4739ab0](https://github.com/y3owk1n/mimi/commit/4739ab031ff10d9fb99266689491240520ee4d1d))
* **tiling:** stop an animation from pulling back a window placed at once ([#479](https://github.com/y3owk1n/mimi/issues/479)) ([1fc9042](https://github.com/y3owk1n/mimi/commit/1fc904291be3eefc9a73d5b39da3122ab8328c93))
* **tiling:** tile a window moved to another display right after a focus change ([#491](https://github.com/y3owk1n/mimi/issues/491)) ([367c640](https://github.com/y3owk1n/mimi/commit/367c64000b3b30fdf4db642135f9a10c181c9a97))
* **tiling:** tile around a window resized right after a focus change ([#492](https://github.com/y3owk1n/mimi/issues/492)) ([d4c2a1e](https://github.com/y3owk1n/mimi/commit/d4c2a1ee8c86823ad2e88ad31149fa66243523c9))

## [0.23.0](https://github.com/y3owk1n/mimi/compare/v0.22.3...v0.23.0) (2026-12-17)


### Features

* **space:** add --whole-app to move every window of an app at once ([#471](https://github.com/y3owk1n/mimi/issues/471)) ([f4ab39e](https://github.com/y3owk1n/mimi/commit/f4ab39e321a34ad7a54ad6ef36ccbe1e37879f5c))


### Bug Fixes

* **permissions:** open the Accessibility list on macOS 27.3 ([#470](https://github.com/y3owk1n/mimi/issues/470)) ([6f4afdf](https://github.com/y3owk1n/mimi/commit/6f4afdffc4e7a1e0bc07b037d52cf12f3fd550de))
* **space:** move windows between spaces again on macOS 27.3 ([#469](https://github.com/y3owk1n/mimi/issues/469)) ([8e8cf60](https://github.com/y3owk1n/mimi/commit/8e8cf60ea977a5ea70a90f338ef3e3171c41ff66))
* **space:** stop a jump of several spaces sliding back on macOS 27.3 ([#467](https://github.com/y3owk1n/mimi/issues/467)) ([06466de](https://github.com/y3owk1n/mimi/commit/06466de65f87ad68b1a1133a89e9efa699855725))

## [0.22.3](https://github.com/y3owk1n/mimi/compare/v0.22.2...v0.22.3) (2026-12-13)


### Bug Fixes

* build the Intel release on Apple silicon ([#465](https://github.com/y3owk1n/mimi/issues/465)) ([44dcfb5](https://github.com/y3owk1n/mimi/commit/44dcfb5c3790ca992cff9ffa121ff3f68c427769))

## [0.22.2](https://github.com/y3owk1n/mimi/compare/v0.22.1...v0.22.2) (2026-12-13)


### Bug Fixes

* **tiling:** let a slow app finish its animation without a second layout ([#459](https://github.com/y3owk1n/mimi/issues/459)) ([b0df83d](https://github.com/y3owk1n/mimi/commit/b0df83d1423a71140b94f6df30b12915411f16ee))
* **tiling:** wait for Mission Control to close before tiling ([#457](https://github.com/y3owk1n/mimi/issues/457)) ([b701d74](https://github.com/y3owk1n/mimi/commit/b701d749cd5890758b1e9bcb4053ba7a245ecbb9))

## [0.22.1](https://github.com/y3owk1n/mimi/compare/v0.22.0...v0.22.1) (2026-11-30)


### Bug Fixes

* **action:** keep resized windows on their current display ([#444](https://github.com/y3owk1n/mimi/issues/444)) ([c2e377c](https://github.com/y3owk1n/mimi/commit/c2e377cd32968cd4902b933e13a860c69dcac330))


### Performance Improvements

* **action:** skip the window list after each write ([#446](https://github.com/y3owk1n/mimi/issues/446)) ([927521c](https://github.com/y3owk1n/mimi/commit/927521c4dc0f0df9b8b97e0698db10e36fdbbcfc))

## [0.22.0](https://github.com/y3owk1n/mimi/compare/v0.21.1...v0.22.0) (2026-11-08)


### Features

* **action:** go back to the previous space with space recent ([#435](https://github.com/y3owk1n/mimi/issues/435)) ([e353da6](https://github.com/y3owk1n/mimi/commit/e353da664e4a141f8ad577fd358aab7f8f108fcd))
* **systray:** show the space on every display in the menu bar ([#440](https://github.com/y3owk1n/mimi/issues/440)) ([32d0ef2](https://github.com/y3owk1n/mimi/commit/32d0ef29a451f8f03432a6558ecc6d876cb1524b))


### Bug Fixes

* **hooks:** report the space that changed in a workspace hook ([#439](https://github.com/y3owk1n/mimi/issues/439)) ([707230e](https://github.com/y3owk1n/mimi/commit/707230ec8d19e92c980c356e4cd8adfc04c00fa9))
* **space:** treat the space with keyboard focus as the active space ([#437](https://github.com/y3owk1n/mimi/issues/437)) ([e744062](https://github.com/y3owk1n/mimi/commit/e744062457cf610b1bea6e6876e115af5a4c0806))

## [0.21.1](https://github.com/y3owk1n/mimi/compare/v0.21.0...v0.21.1) (2026-10-13)


### Bug Fixes

* **action:** switch off enhanced accessibility while resizing or moving a window ([#421](https://github.com/y3owk1n/mimi/issues/421)) ([62bc311](https://github.com/y3owk1n/mimi/commit/62bc3117c068d8134a746054d910b43edd954a5f))
* **native:** log a failed enhanced interface write only when the setting stayed ([#422](https://github.com/y3owk1n/mimi/issues/422)) ([6f2c319](https://github.com/y3owk1n/mimi/commit/6f2c319fec22a91591284b1f6c61a5b61dc51fb1))
* **tiling:** switch off enhanced accessibility while placing windows without animation ([#419](https://github.com/y3owk1n/mimi/issues/419)) ([22075a0](https://github.com/y3owk1n/mimi/commit/22075a0e617b3e831793ed538430e4924b570de6))


### Documentation

* **installation:** install the nightly build with Homebrew ([#424](https://github.com/y3owk1n/mimi/issues/424)) ([9c220e8](https://github.com/y3owk1n/mimi/commit/9c220e83e9063098dceaec23d0e2861b97f65bd5))

## [0.21.0](https://github.com/y3owk1n/mimi/compare/v0.20.3...v0.21.0) (2026-10-10)


### Features

* **cli:** cycle spaces on one display with --same-display ([#400](https://github.com/y3owk1n/mimi/issues/400)) ([e33fd98](https://github.com/y3owk1n/mimi/commit/e33fd986072156cc02e1db9b465a9e8142b809fd))
* **cli:** focus a window on another space with focus_window --number ([#401](https://github.com/y3owk1n/mimi/issues/401)) ([ee1fdaf](https://github.com/y3owk1n/mimi/commit/ee1fdafa53a69ea0236dd789afc5a59692f7b798))
* **cli:** print status and doctor as JSON with --json ([#402](https://github.com/y3owk1n/mimi/issues/402)) ([64aaf31](https://github.com/y3owk1n/mimi/commit/64aaf31a79baf7b611594e91e146b125563bbdd9))
* **cli:** report how a config reload went ([#399](https://github.com/y3owk1n/mimi/issues/399)) ([8007016](https://github.com/y3owk1n/mimi/commit/8007016347f2f5602354ad3524a1f22fc87a577e))
* **cli:** report the frontmost window in full from query window ([#394](https://github.com/y3owk1n/mimi/issues/394)) ([c703e71](https://github.com/y3owk1n/mimi/commit/c703e7162d5ac4ea0a296dab24ac41262d2a594d))
* **cli:** take --number on resize_window and the move actions ([#396](https://github.com/y3owk1n/mimi/issues/396)) ([b07d616](https://github.com/y3owk1n/mimi/commit/b07d61628448a1439d812444b3f2c175d92bb424))
* **hooks:** pass the window's number to window hooks ([#395](https://github.com/y3owk1n/mimi/issues/395)) ([0a8db18](https://github.com/y3owk1n/mimi/commit/0a8db182cc1950c124ddcc3cf6fb14fe9385c1bc))
* **hooks:** report the closed window's number on window_closed ([#397](https://github.com/y3owk1n/mimi/issues/397)) ([87c040b](https://github.com/y3owk1n/mimi/commit/87c040b23ec067dc4cc82e7765de3f4c3fb63cfa))
* **hooks:** watch every event kind while hooks tail is connected ([#398](https://github.com/y3owk1n/mimi/issues/398)) ([eb5d10c](https://github.com/y3owk1n/mimi/commit/eb5d10c80eb53b8ae1ba801c0bdaf692b4b8d80a))


### Bug Fixes

* **border,action:** detect Mission Control and App Expose properly ([#361](https://github.com/y3owk1n/mimi/issues/361)) ([f470f1f](https://github.com/y3owk1n/mimi/commit/f470f1f4e0c64fc056310a09fe3a2ff855337e6d))
* **build:** fill the Info.plist versions in just bundle and the nix build ([#385](https://github.com/y3owk1n/mimi/issues/385)) ([7ef416b](https://github.com/y3owk1n/mimi/commit/7ef416be00f915cacc1dc1c126188bc22bfe7650))
* **build:** stamp the man pages with the release version ([#408](https://github.com/y3owk1n/mimi/issues/408)) ([3b7f32e](https://github.com/y3owk1n/mimi/commit/3b7f32e3554cb6a3c3622ccf328aa8bb4624387d))
* **cli:** list every subcommand in the query and action help ([#409](https://github.com/y3owk1n/mimi/issues/409)) ([9ff5dab](https://github.com/y3owk1n/mimi/commit/9ff5dab79901f9f81d648ba74185529fb5994677))
* **cli:** make -v print debug logs ([#378](https://github.com/y3owk1n/mimi/issues/378)) ([5f790aa](https://github.com/y3owk1n/mimi/commit/5f790aae375577df3bf92594a8f2cc911c3ac6bb))
* **cli:** make the apply_frames example pick out a layout's frames ([#410](https://github.com/y3owk1n/mimi/issues/410)) ([32cff0f](https://github.com/y3owk1n/mimi/commit/32cff0fb0bafabf5df48d5ad0b8f667064c9f663))
* **cli:** print command results on stdout ([#407](https://github.com/y3owk1n/mimi/issues/407)) ([bf484fe](https://github.com/y3owk1n/mimi/commit/bf484fea42c4f616bab757c4a1cea33b4d95f213))
* **config:** keep a 0 drop zone or stack bar size instead of the default ([#406](https://github.com/y3owk1n/mimi/issues/406)) ([063887c](https://github.com/y3owk1n/mimi/commit/063887c04a7904292d07bbcef149f0c04cbca1de))
* **config:** reject a hook title filter that is not a regular expression ([#372](https://github.com/y3owk1n/mimi/issues/372)) ([074fbf2](https://github.com/y3owk1n/mimi/commit/074fbf2b4b2f9f1427a4cb9c70dd5955dabbd1db))
* **config:** reject an unknown field in a [[hooks]] table entry ([#404](https://github.com/y3owk1n/mimi/issues/404)) ([51b0fdd](https://github.com/y3owk1n/mimi/commit/51b0fdd3d6db05d543e2f53d20a160163e3ff177))
* **config:** stop mimi config init replacing an existing config ([#373](https://github.com/y3owk1n/mimi/issues/373)) ([81ffc16](https://github.com/y3owk1n/mimi/commit/81ffc162b86fe8d04aba9c65652c48307a4299f5))
* **daemon:** never follow a link when emptying the captured logs ([#388](https://github.com/y3owk1n/mimi/issues/388)) ([91044dd](https://github.com/y3owk1n/mimi/commit/91044dd79f87bac69bb418e58fff9b3ab897c07f))
* **daemon:** refuse to start a second daemon and stop signalling stale PIDs ([#370](https://github.com/y3owk1n/mimi/issues/370)) ([5e5b18b](https://github.com/y3owk1n/mimi/commit/5e5b18b94619c0c146716278e6b93eaa6fd3758c))
* **daemon:** warn about each subscriber's first dropped event ([#380](https://github.com/y3owk1n/mimi/issues/380)) ([ae42aa3](https://github.com/y3owk1n/mimi/commit/ae42aa350eeca3b585d7abe524569a301e52e513))
* **doctor:** suggest a layout command that works when the layout check fails ([#412](https://github.com/y3owk1n/mimi/issues/412)) ([47630a1](https://github.com/y3owk1n/mimi/commit/47630a11cc8d4d6b28efb2a6a9f33ca955a2b0a2))
* **hooks,tiling:** kill everything a hook or layout started when it times out ([#366](https://github.com/y3owk1n/mimi/issues/366)) ([ea566c7](https://github.com/y3owk1n/mimi/commit/ea566c78107931c28251d45f7d79ffee5369d1df))
* **hooks:** leave mimi_PID empty when the event has no app ([#405](https://github.com/y3owk1n/mimi/issues/405)) ([1c07df6](https://github.com/y3owk1n/mimi/commit/1c07df6650d99b9270860b25921586228daae2c8))
* **hooks:** stop a window title running as code inside a quoted hook variable ([#364](https://github.com/y3owk1n/mimi/issues/364)) ([19b1c30](https://github.com/y3owk1n/mimi/commit/19b1c30aa7d0aa352f872d4f9561e31c5e0a3b96))
* **logging:** make the event log opt-in and rotate it ([#381](https://github.com/y3owk1n/mimi/issues/381)) ([15d757e](https://github.com/y3owk1n/mimi/commit/15d757e5038c137957aeb932fded2a96e1e7fbef))
* **observe:** read whether window observers are enabled under the lock ([#389](https://github.com/y3owk1n/mimi/issues/389)) ([363589e](https://github.com/y3owk1n/mimi/commit/363589e2c725a88233f6c09013a8c3cc67576090))
* **service:** make mimi services stop keep the service stopped ([#371](https://github.com/y3owk1n/mimi/issues/371)) ([b2b462c](https://github.com/y3owk1n/mimi/commit/b2b462c6e2d724be4d7c9f00323b13386900b200))
* **space:** stop a cross-display space switch clicking into the target display ([#368](https://github.com/y3owk1n/mimi/issues/368)) ([33a5a45](https://github.com/y3owk1n/mimi/commit/33a5a45772499d4b4d308952890065d354f372de))
* **space:** stop a space switch reporting success when it posted no swipe ([#367](https://github.com/y3owk1n/mimi/issues/367)) ([d4069fb](https://github.com/y3owk1n/mimi/commit/d4069fbe2e3cc63cb4c3d85e5924b44932a5f21b))
* **status,doctor:** report the daemon's own Accessibility grant ([#379](https://github.com/y3owk1n/mimi/issues/379)) ([a85ac25](https://github.com/y3owk1n/mimi/commit/a85ac25733f7def1cbde6978db448f3b8c4d9962))
* **tiling:** report a resident layout that exited as a layout failure ([#392](https://github.com/y3owk1n/mimi/issues/392)) ([44e56b9](https://github.com/y3owk1n/mimi/commit/44e56b9ff623c1d4cc2912ff0130fdc5b56f75fa))
* **tiling:** rewrite a refused frame through the serializer ([#390](https://github.com/y3owk1n/mimi/issues/390)) ([00c8edb](https://github.com/y3owk1n/mimi/commit/00c8edbfbd05524ebcef0707aabd6a508ecc0a1b))
* **tiling:** stop a layout pass delaying hooks and borders until it ends ([#365](https://github.com/y3owk1n/mimi/issues/365)) ([04507e7](https://github.com/y3owk1n/mimi/commit/04507e78e93cbd07abb9f39af334b06d42a481a4))
* **tiling:** write the learned minimums through a renamed temp file ([#391](https://github.com/y3owk1n/mimi/issues/391)) ([d6632f0](https://github.com/y3owk1n/mimi/commit/d6632f07782457f88079c3507cdc9b9779ee6532))
* **window:** report no active window instead of a frame error for an app with none ([#369](https://github.com/y3owk1n/mimi/issues/369)) ([e68daf9](https://github.com/y3owk1n/mimi/commit/e68daf9e2b86574725bf056bf3bb53b4bc82838c))


### Performance Improvements

* **tiling:** reuse window titles when reading frames back ([#376](https://github.com/y3owk1n/mimi/issues/376)) ([b7f0303](https://github.com/y3owk1n/mimi/commit/b7f030324cf070ec788202cb55959510c37c5bf2))
* **tiling:** stop waiting on new windows the rules keep out ([#374](https://github.com/y3owk1n/mimi/issues/374)) ([5cc4f2f](https://github.com/y3owk1n/mimi/commit/5cc4f2fae02587f1b7ef57370789f53cb04d5a79))
* **tiling:** stop writing frames to windows already at them ([#375](https://github.com/y3owk1n/mimi/issues/375)) ([e6dc6f9](https://github.com/y3owk1n/mimi/commit/e6dc6f9583e36a31d7fbd75fe26205458f946528))


### Improvements

* **tiling:** log what a pass spent and which windows it left out ([#382](https://github.com/y3owk1n/mimi/issues/382)) ([9ce5cf1](https://github.com/y3owk1n/mimi/commit/9ce5cf1ce1ed8d37c1ac07b87aa1f9226ef9797d))


### Documentation

* bring the architecture, hook, and troubleshooting docs in line with the code ([#393](https://github.com/y3owk1n/mimi/issues/393)) ([e4c227b](https://github.com/y3owk1n/mimi/commit/e4c227b8a86218b878c0dadbfa067c57947fda17))
* correct the docs and skills against the code before the beta release ([#413](https://github.com/y3owk1n/mimi/issues/413)) ([941ea9d](https://github.com/y3owk1n/mimi/commit/941ea9dfa6263d0e4ae76676d2731b9a1c3b3355))
* **readme:** mark mimi as beta ([#403](https://github.com/y3owk1n/mimi/issues/403)) ([ea8fcec](https://github.com/y3owk1n/mimi/commit/ea8fcec5298749a029e9f2309096cc14868c14bb))
* **tiling:** note that drag previews run a oneshot layout up to 25 times a second ([#377](https://github.com/y3owk1n/mimi/issues/377)) ([479a33e](https://github.com/y3owk1n/mimi/commit/479a33e9f103d7f3a11a47aec82701a2e4693746))

## [0.20.3](https://github.com/y3owk1n/mimi/compare/v0.20.2...v0.20.3) (2026-10-07)


### Bug Fixes

* **border:** keep the focused border off a floating picture in picture window ([#359](https://github.com/y3owk1n/mimi/issues/359)) ([a70d6e1](https://github.com/y3owk1n/mimi/commit/a70d6e1f7ea5ab5b5d827bb10459b521be439701))
* **observe:** tile the first window of an app that was slow to accept the observer ([#356](https://github.com/y3owk1n/mimi/issues/356)) ([72bea91](https://github.com/y3owk1n/mimi/commit/72bea915c29b64dd4ba041c55408e3c9cf094e6e))
* **space:** switch spaces on macOS 27 when natural scrolling is off ([#354](https://github.com/y3owk1n/mimi/issues/354)) ([367fe06](https://github.com/y3owk1n/mimi/commit/367fe06042165db901faa02d1b2439232ba3c509))
* **tiling:** forget a window's minimum size once it takes a smaller frame ([#351](https://github.com/y3owk1n/mimi/issues/351)) ([4bf00ef](https://github.com/y3owk1n/mimi/commit/4bf00efc32e58095c3b5746bafb544a24e656696))
* **tiling:** keep a native tab group in place when its tabs switch ([#355](https://github.com/y3owk1n/mimi/issues/355)) ([c0672c6](https://github.com/y3owk1n/mimi/commit/c0672c6a33d7ba3c3f304aad972c05f4e9289536))
* **tiling:** leave browser extension popups untiled ([#358](https://github.com/y3owk1n/mimi/issues/358)) ([c024b84](https://github.com/y3owk1n/mimi/commit/c024b840eb3e861e1932eaae365b1ede15ec3533))
* **tiling:** recognize a new native tab while its frame is still settling ([#357](https://github.com/y3owk1n/mimi/issues/357)) ([5d51a7f](https://github.com/y3owk1n/mimi/commit/5d51a7f04093cead2bb589ea227adbb0f99ea612))

## [0.20.2](https://github.com/y3owk1n/mimi/compare/v0.20.1...v0.20.2) (2026-10-03)


### Bug Fixes

* **config:** keep reloading after the config file is deleted and recreated ([#342](https://github.com/y3owk1n/mimi/issues/342)) ([e070a84](https://github.com/y3owk1n/mimi/commit/e070a844c342c3419abb3db5bdbb5b7f96f2e003))
* **config:** report misspelled keys instead of ignoring them ([#343](https://github.com/y3owk1n/mimi/issues/343)) ([fbed2e8](https://github.com/y3owk1n/mimi/commit/fbed2e8bc480cd9d0efd4841d0ff82825abd2210))
* **ipc:** stop the daemon spinning when it cannot accept connections ([#345](https://github.com/y3owk1n/mimi/issues/345)) ([70cb524](https://github.com/y3owk1n/mimi/commit/70cb524114a7c823865e2cd3eb6333580ff30faa))
* **space:** find the cursor's display when SkyLight cannot read the cursor ([#344](https://github.com/y3owk1n/mimi/issues/344)) ([d8d519a](https://github.com/y3owk1n/mimi/commit/d8d519a4b433a3aabcb33d622100e87c572e7d85))
* **space:** judge a window-to-space move by where the window lands ([#346](https://github.com/y3owk1n/mimi/issues/346)) ([bda6330](https://github.com/y3owk1n/mimi/commit/bda6330109c8209a41131c993786cbc935653558))
* **tiling:** keep Safari's video full-screen window out of the layout ([#332](https://github.com/y3owk1n/mimi/issues/332)) ([7556650](https://github.com/y3owk1n/mimi/commit/7556650ec3623eb78bb8427da5be048dab96e466))
* **tiling:** keep the layout when the Dock switches spaces ([#334](https://github.com/y3owk1n/mimi/issues/334)) ([ac82793](https://github.com/y3owk1n/mimi/commit/ac827934b00393d8f5f91e062074cf11b38701f5))


### Performance Improvements

* **border:** keep each border to thin strips around its window ([#335](https://github.com/y3owk1n/mimi/issues/335)) ([0e9fc2e](https://github.com/y3owk1n/mimi/commit/0e9fc2e1d235a16a3b30ef66f3e4001da76da30e))
* **border:** stop resizes leaving the daemon's memory high ([#336](https://github.com/y3owk1n/mimi/issues/336)) ([6d8d87f](https://github.com/y3owk1n/mimi/commit/6d8d87fe176273a62108689d283044821d73964d))


### Improvements

* **log:** log what failed silently and quiet the drag noise ([#341](https://github.com/y3owk1n/mimi/issues/341)) ([c011642](https://github.com/y3owk1n/mimi/commit/c0116428181e3d53df33984e1647118bf873b3fb))
* **log:** put daemon logs at the right level and wording ([#338](https://github.com/y3owk1n/mimi/issues/338)) ([0a04e1b](https://github.com/y3owk1n/mimi/commit/0a04e1b0a067f2c8b320c70af63308462ddcc3a0))
* **log:** readable one-line console logs ([#337](https://github.com/y3owk1n/mimi/issues/337)) ([87b5f8b](https://github.com/y3owk1n/mimi/commit/87b5f8bf8e5ef9d99d235127cdd7163736213c61))
* **native:** log the native failures that were silent ([#340](https://github.com/y3owk1n/mimi/issues/340)) ([ce44559](https://github.com/y3owk1n/mimi/commit/ce445598e882f337b1dc6a5e39496988858813df))
* **native:** route native logs through the daemon logger ([#339](https://github.com/y3owk1n/mimi/issues/339)) ([d840fb4](https://github.com/y3owk1n/mimi/commit/d840fb4bfd0010ef573ccc1e614e621ce39f1455))

## [0.20.1](https://github.com/y3owk1n/mimi/compare/v0.20.0...v0.20.1) (2026-09-27)


### Bug Fixes

* quiet the console and skip animating windows already in place ([#327](https://github.com/y3owk1n/mimi/issues/327)) ([5ed2781](https://github.com/y3owk1n/mimi/commit/5ed278112dd449365eb311ff109900d2cd5af12c))

## [0.20.0](https://github.com/y3owk1n/mimi/compare/v0.19.0...v0.20.0) (2026-09-17)


### Features

* **cli:** add mimi doctor to run the troubleshooting checks ([#304](https://github.com/y3owk1n/mimi/issues/304)) ([3c65173](https://github.com/y3owk1n/mimi/commit/3c65173cc0929eb457427fbdd57d353f933a3131))
* **cli:** add mimi hooks list and mimi hooks fire ([#313](https://github.com/y3owk1n/mimi/issues/313)) ([010d205](https://github.com/y3owk1n/mimi/commit/010d20568844cdfbf09faa53b0f930db78c957ed))
* **cli:** add mimi hooks tail to stream the daemon's events ([#317](https://github.com/y3owk1n/mimi/issues/317)) ([5fbf9e0](https://github.com/y3owk1n/mimi/commit/5fbf9e0c81e885daacb95b901e1d9386263cdc38))
* **cli:** check every layout answers a sample input in mimi doctor ([#306](https://github.com/y3owk1n/mimi/issues/306)) ([0b57cb6](https://github.com/y3owk1n/mimi/commit/0b57cb6faee7ca750c20a8dc8f65b55e70e64fa2))
* **cli:** report the daemon's build in mimi status and mimi doctor ([#305](https://github.com/y3owk1n/mimi/issues/305)) ([7d1f59f](https://github.com/y3owk1n/mimi/commit/7d1f59f0543b7790754438f2d8d52ef90e5087c8))
* **hooks:** filter window and workspace hooks by display ([#318](https://github.com/y3owk1n/mimi/issues/318)) ([07db30b](https://github.com/y3owk1n/mimi/commit/07db30b7ab7b14557e480c9fe57b2419edd74b67))
* **hooks:** fire on_appearance_changed when light or dark mode switches ([#308](https://github.com/y3owk1n/mimi/issues/308)) ([ed86d41](https://github.com/y3owk1n/mimi/commit/ed86d415ff210b969fcae8c7573cb384414db158))
* **hooks:** fire on_screen_locked and on_screen_unlocked ([#309](https://github.com/y3owk1n/mimi/issues/309)) ([fc5cebb](https://github.com/y3owk1n/mimi/commit/fc5cebb8b10650543447e7faa39d2601957a81d9))
* **hooks:** give every hook the event as JSON on stdin ([#312](https://github.com/y3owk1n/mimi/issues/312)) ([b07d8d0](https://github.com/y3owk1n/mimi/commit/b07d8d0da1a62ff85185d28128a41bf14812edc4))
* **hooks:** tell on_display_changed hooks which displays are connected ([#310](https://github.com/y3owk1n/mimi/issues/310)) ([8395b0f](https://github.com/y3owk1n/mimi/commit/8395b0f810b2f303d2fac7cc272efef13c526613))
* **tiling:** change the padding at runtime with mimi tiling cmd padding ([#302](https://github.com/y3owk1n/mimi/issues/302)) ([e8fd9e0](https://github.com/y3owk1n/mimi/commit/e8fd9e049e11ab115f541c575abb7c185f4a1edc))
* **tiling:** keep a display edge clear with PADDING in rules.py ([#300](https://github.com/y3owk1n/mimi/issues/300)) ([24da94c](https://github.com/y3owk1n/mimi/commit/24da94cfeadf3471fb9bc1746122f8ad6829095c))
* **tiling:** mark the window a drop would act on while dragging ([#314](https://github.com/y3owk1n/mimi/issues/314)) ([20bcc5d](https://github.com/y3owk1n/mimi/commit/20bcc5d59b472d55a78fdd58b8a1ea9b9f1b0751))
* **tiling:** tell the layout which modifier keys a drag was held with ([#315](https://github.com/y3owk1n/mimi/issues/315)) ([658c13e](https://github.com/y3owk1n/mimi/commit/658c13e2ffe6998bdef8166b897283791c64d7ca))
* **tiling:** tile a floated window again with an option-drag ([#320](https://github.com/y3owk1n/mimi/issues/320)) ([f05d0c8](https://github.com/y3owk1n/mimi/commit/f05d0c8896228a0ac4bfdc2afb88634ffcf7881f))


### Bug Fixes

* **border:** drop the border of a window closed with Command-W ([#303](https://github.com/y3owk1n/mimi/issues/303)) ([a8320d3](https://github.com/y3owk1n/mimi/commit/a8320d39a21fd2300a5dc07d74d7867e138fc731))
* **space:** fail a space switch the Dock did not take ([#307](https://github.com/y3owk1n/mimi/issues/307)) ([3137dec](https://github.com/y3owk1n/mimi/commit/3137dece6002f3ffcc8fb570e71bad8c277fc68b))
* **tiling:** leave focus on a window a rule keeps out after a close ([#321](https://github.com/y3owk1n/mimi/issues/321)) ([0bc6805](https://github.com/y3owk1n/mimi/commit/0bc6805ff3d41743c05dc927f3c96f35dcfeee4e))
* **tiling:** let a floated window tile again after togglefloat ([#319](https://github.com/y3owk1n/mimi/issues/319)) ([ad8a0cb](https://github.com/y3owk1n/mimi/commit/ad8a0cbf32a1e8b8d13ffafe258a0f839cd2d858))


### Documentation

* add the layout contract reference and the hook environment matrix ([#311](https://github.com/y3owk1n/mimi/issues/311)) ([e12e8dd](https://github.com/y3owk1n/mimi/commit/e12e8dd7888f7e0174428586ceb07960cb655582))

## [0.19.0](https://github.com/y3owk1n/mimi/compare/v0.18.0...v0.19.0) (2026-09-15)


### Features

* **border:** draw the border inside the window with placement = "inside" ([#292](https://github.com/y3owk1n/mimi/issues/292)) ([c99bcb5](https://github.com/y3owk1n/mimi/commit/c99bcb5d4611cd45b7b4733b5c966b7e7628f527))
* **border:** skip the border for a window alone on its space ([#293](https://github.com/y3owk1n/mimi/issues/293)) ([6a7274b](https://github.com/y3owk1n/mimi/commit/6a7274b5828fc0cacf63ac2e9b1e66f80b9664fa))


### Bug Fixes

* **border:** hide borders with their windows in Mission Control and Show Desktop ([#291](https://github.com/y3owk1n/mimi/issues/291)) ([b662a26](https://github.com/y3owk1n/mimi/commit/b662a26775648d1222c992aa209fc79f93efb7f6))
* **border:** keep an inside border above a window its app raises ([#295](https://github.com/y3owk1n/mimi/issues/295)) ([11fc6b9](https://github.com/y3owk1n/mimi/commit/11fc6b97018568b36ab6ebda88c5a7d30732d241))
* **border:** stop an inside border flashing on every click ([#296](https://github.com/y3owk1n/mimi/issues/296)) ([32b095b](https://github.com/y3owk1n/mimi/commit/32b095bc4e1b4b852a78be0becd8252be7387978))
* **border:** stop an inside border flashing when its window is clicked ([#299](https://github.com/y3owk1n/mimi/issues/299)) ([ec12358](https://github.com/y3owk1n/mimi/commit/ec123583790d4da710ca1659b0877689af05cef4))
* **border:** stop the border flashing and drifting while a window resizes ([#297](https://github.com/y3owk1n/mimi/issues/297)) ([6e439ad](https://github.com/y3owk1n/mimi/commit/6e439adb71efe5612614e6b23b7d278ba62ab3cb))
* **focus:** follow the mouse between two windows of one application ([#298](https://github.com/y3owk1n/mimi/issues/298)) ([7c3dd53](https://github.com/y3owk1n/mimi/commit/7c3dd53d78b465d58ababd7f9f5a95b9529a865c))
* **mouse:** stop focus_follows_mouse focusing the window under a menu or panel ([#294](https://github.com/y3owk1n/mimi/issues/294)) ([68a6c0f](https://github.com/y3owk1n/mimi/commit/68a6c0f874a088e45f3b376d17370e3d70136ce3))
* **tiling:** stop learning a window minimum from a clamped frame ([#289](https://github.com/y3owk1n/mimi/issues/289)) ([5d79f5d](https://github.com/y3owk1n/mimi/commit/5d79f5d1a8538f96963f52e350b4e4689afe106b))

## [0.18.0](https://github.com/y3owk1n/mimi/compare/v0.17.0...v0.18.0) (2026-09-14)


### Features

* **action,hooks:** focus a display, and hook sleep, wake and display changes ([#281](https://github.com/y3owk1n/mimi/issues/281)) ([62f7c7e](https://github.com/y3owk1n/mimi/commit/62f7c7e63d02d3b1af0d72c829c2c72e97ec1968))
* **action,query:** list the windows in the Dock, and restore one by number ([#283](https://github.com/y3owk1n/mimi/issues/283)) ([4d06869](https://github.com/y3owk1n/mimi/commit/4d06869e38a24824b8a315d2de5d3d0eefad8bc4))
* **action:** close, minimize and full-screen a window, and resize by a delta ([#280](https://github.com/y3owk1n/mimi/issues/280)) ([3a74140](https://github.com/y3owk1n/mimi/commit/3a74140aecfa269de8df6c608486b4f64c55ce45))
* **mouse:** give keyboard focus to the window the pointer rests on ([#282](https://github.com/y3owk1n/mimi/issues/282)) ([6a30901](https://github.com/y3owk1n/mimi/commit/6a3090107daec517404181dddbea2b0cbf1925dd))
* **query:** list every space, and say which space and display a window is on ([#278](https://github.com/y3owk1n/mimi/issues/278)) ([f172639](https://github.com/y3owk1n/mimi/commit/f172639733529871fac4d461ab639b9d714caf4b))
* **rules:** open a window on a chosen space or display ([#285](https://github.com/y3owk1n/mimi/issues/285)) ([49a4645](https://github.com/y3owk1n/mimi/commit/49a4645decad460c4814339667036651dcb998c8))
* **rules:** place the windows already open when the daemon starts ([#286](https://github.com/y3owk1n/mimi/issues/286)) ([2a6dbae](https://github.com/y3owk1n/mimi/commit/2a6dbae9baec301c4bf41727ae1ce2e88829cda5))
* **tiling:** keep windows out of every layout with rules in config.toml ([#279](https://github.com/y3owk1n/mimi/issues/279)) ([1b60385](https://github.com/y3owk1n/mimi/commit/1b60385f5bbae86389636d932ee4401c558dab0c))
* **tiling:** run a different layout on a chosen display or space ([#284](https://github.com/y3owk1n/mimi/issues/284)) ([b94e441](https://github.com/y3owk1n/mimi/commit/b94e441062f62f1c091672d3ff4502323f7ab90d))


### Bug Fixes

* **build:** pin the macOS 14.0 floor in cgo flags and the app bundle ([#276](https://github.com/y3owk1n/mimi/issues/276)) ([55093c9](https://github.com/y3owk1n/mimi/commit/55093c9ea00059a8003b655a28ecabdadd5131a6))
* **tiling:** read a window twice before taking its size as a minimum ([#287](https://github.com/y3owk1n/mimi/issues/287)) ([116a874](https://github.com/y3owk1n/mimi/commit/116a87445b2f12f0f6119aabf440ea15cc21c528))

## [0.17.0](https://github.com/y3owk1n/mimi/compare/v0.16.0...v0.17.0) (2026-09-14)


### Features

* **tiling:** give layouts the minimum size a window refuses to go under ([#275](https://github.com/y3owk1n/mimi/issues/275)) ([05dd83a](https://github.com/y3owk1n/mimi/commit/05dd83a51223a98e6d4d6b8fa8a899e5ff342da2))


### Documentation

* **cli:** describe the per-display array that tiling preview prints ([#272](https://github.com/y3owk1n/mimi/issues/272)) ([28439b9](https://github.com/y3owk1n/mimi/commit/28439b98b9f81972b5b1a138705ec35427a6c33d))
* **skills:** add ask-mimi, setup-config and setup-layout skills for users ([#270](https://github.com/y3owk1n/mimi/issues/270)) ([7e8fad7](https://github.com/y3owk1n/mimi/commit/7e8fad735a8e64880525ab0656c06092648b3bd5))
* **skills:** cover changing an existing tiling setup in setup-layout ([#273](https://github.com/y3owk1n/mimi/issues/273)) ([419dc41](https://github.com/y3owk1n/mimi/commit/419dc41f1cfe1396af365d84a0584f4f7cc4b90f))

## [0.16.0](https://github.com/y3owk1n/mimi/compare/v0.15.0...v0.16.0) (2026-09-13)


### Features

* **action:** focus a window by its number ([#254](https://github.com/y3owk1n/mimi/issues/254)) ([8f8cc5d](https://github.com/y3owk1n/mimi/commit/8f8cc5d8a20dd6dd51d911ede5798e96f4c83d5b))
* **tiling:** draw the windows a layout stacked as a deck of cards ([#262](https://github.com/y3owk1n/mimi/issues/262)) ([0eec774](https://github.com/y3owk1n/mimi/commit/0eec774a7534149c9432867614a25b872bf9a1a3))
* **tiling:** let a bsp leaf hold more than one window ([#261](https://github.com/y3owk1n/mimi/issues/261)) ([75c2bcd](https://github.com/y3owk1n/mimi/commit/75c2bcdea4fd62a49c2098c778433c6433796dff))
* **tiling:** let a layout say which windows it is not managing ([#256](https://github.com/y3owk1n/mimi/issues/256)) ([7d3fcbe](https://github.com/y3owk1n/mimi/commit/7d3fcbe62edf9dda58f22c60520f666ff41001db))
* **tiling:** let a strip column hold its windows in one place ([#260](https://github.com/y3owk1n/mimi/issues/260)) ([4612dd3](https://github.com/y3owk1n/mimi/commit/4612dd3e766cfe221e6996cf05e71bb3a39f5cfd))
* **tiling:** show the state the daemon holds, and let one space start over ([#257](https://github.com/y3owk1n/mimi/issues/257)) ([1f3dc8a](https://github.com/y3owk1n/mimi/commit/1f3dc8ac8eb84f14207bebde0b6e69076300e70e))
* **tiling:** stack windows in one place and mark how many are there ([#258](https://github.com/y3owk1n/mimi/issues/258)) ([1f18b98](https://github.com/y3owk1n/mimi/commit/1f18b98f3bb367933f7bf686e3de21c6a67242ce))
* **tiling:** tell a layout where each window sits in the stacking order ([#255](https://github.com/y3owk1n/mimi/issues/255)) ([4afe26e](https://github.com/y3owk1n/mimi/commit/4afe26efbfe4a54bff912f4147e264b963a96be8))


### Bug Fixes

* **border:** keep borders under their windows, on new windows and off full screen ([#265](https://github.com/y3owk1n/mimi/issues/265)) ([1f7ae3e](https://github.com/y3owk1n/mimi/commit/1f7ae3edaa65884f54f7472ea16d2312537f6f57))
* **cli:** show a layout's input when the layout is resident ([#259](https://github.com/y3owk1n/mimi/issues/259)) ([91e00c2](https://github.com/y3owk1n/mimi/commit/91e00c259f41a5fa0ca732a2c061fd0ea7376a23))
* **nix:** respect services.mimi.launchd.enable in the nix-darwin module ([#268](https://github.com/y3owk1n/mimi/issues/268)) ([4cdd7b2](https://github.com/y3owk1n/mimi/commit/4cdd7b22efc27b8fa9c71030ee8e6f049510c90f))
* **tiling:** key a layout's state to the space itself, not its place in Mission Control ([#253](https://github.com/y3owk1n/mimi/issues/253)) ([5b2bb47](https://github.com/y3owk1n/mimi/commit/5b2bb4738bb71f6968262e63ca6d701cde73a449))
* **tiling:** lay the desktop out when a display comes or goes ([#251](https://github.com/y3owk1n/mimi/issues/251)) ([0f2d0e9](https://github.com/y3owk1n/mimi/commit/0f2d0e97bd2afba73b08171b722e38ddddfa56f7))


### Documentation

* rewrite the readme and correct the guides against the code ([#267](https://github.com/y3owk1n/mimi/issues/267)) ([b7b3c7a](https://github.com/y3owk1n/mimi/commit/b7b3c7a89c9a68d895fffdc9ade0687e382ee86f))

## [0.15.0](https://github.com/y3owk1n/mimi/compare/v0.14.0...v0.15.0) (2026-09-12)


### Features

* **config:** write colours with the alpha first, as #aarrggbb ([#248](https://github.com/y3owk1n/mimi/issues/248)) ([85df286](https://github.com/y3owk1n/mimi/commit/85df2863c0f6b1d98e96e1e9e52c8061a3262dae))
* **tiling:** animate through Accessibility only, without blocking the pass ([#246](https://github.com/y3owk1n/mimi/issues/246)) ([cb72555](https://github.com/y3owk1n/mimi/commit/cb725557b9e80cf58f68ad48483714afe02ec0d8))
* **tiling:** animate through Accessibility without capturing the screen ([#245](https://github.com/y3owk1n/mimi/issues/245)) ([3af4232](https://github.com/y3owk1n/mimi/commit/3af423255df304f9cbae272ff79623f3b8fb564a))
* **tiling:** show where a dragged window would land, and wait for the drop ([#247](https://github.com/y3owk1n/mimi/issues/247)) ([38cf7b5](https://github.com/y3owk1n/mimi/commit/38cf7b50041e0821c1fca334748cfce6d330a994))


### Bug Fixes

* **border:** follow a dragged window at every step ([#249](https://github.com/y3owk1n/mimi/issues/249)) ([85dbb8f](https://github.com/y3owk1n/mimi/commit/85dbb8f861e9d1a44081e6ed73cb5e36951a59f5))
* **tiling:** copy parked pictures without leaving a CoreGraphics cache ([#244](https://github.com/y3owk1n/mimi/issues/244)) ([87bdd9a](https://github.com/y3owk1n/mimi/commit/87bdd9a44d1f718d1af0f57920e13f4dd5321648))
* **tiling:** keep a drag smooth while the drop zone previews it ([#250](https://github.com/y3owk1n/mimi/issues/250)) ([bdabcaa](https://github.com/y3owk1n/mimi/commit/bdabcaaf9b5a715f06abb3052396580c81709519))


### Performance Improvements

* **tiling:** budget the parked pictures and let the screen still go ([#243](https://github.com/y3owk1n/mimi/issues/243)) ([1d3964a](https://github.com/y3owk1n/mimi/commit/1d3964aa0479d64a676f2a377446c63b86fc0199))
* **tiling:** clip proxies by corner radius instead of mask captures ([#241](https://github.com/y3owk1n/mimi/issues/241)) ([dc43337](https://github.com/y3owk1n/mimi/commit/dc43337ceca495bfb5bad68db31cac61c28be640))

## [0.14.0](https://github.com/y3owk1n/mimi/compare/v0.13.1...v0.14.0) (2026-09-10)


### Features

* **tiling:** run layout commands before and after the frames ([#238](https://github.com/y3owk1n/mimi/issues/238)) ([7d24ea0](https://github.com/y3owk1n/mimi/commit/7d24ea064c22f3311f5ee3091b8f9a5158eaaae4))


### Bug Fixes

* **tiling:** stop floating browser windows titled Settings ([#236](https://github.com/y3owk1n/mimi/issues/236)) ([428626c](https://github.com/y3owk1n/mimi/commit/428626c0130161524b4211656258f4ea72beedd8))


### Performance Improvements

* **tiling:** shorten a pass and bound the before and after lines ([#239](https://github.com/y3owk1n/mimi/issues/239)) ([b605012](https://github.com/y3owk1n/mimi/commit/b60501261437d6c997b5dbfed63ba65be6f99342))

## [0.13.1](https://github.com/y3owk1n/mimi/compare/v0.13.0...v0.13.1) (2026-09-10)


### Bug Fixes

* **native:** build window capture against Xcode 26 SDKs ([#234](https://github.com/y3owk1n/mimi/issues/234)) ([b033ba2](https://github.com/y3owk1n/mimi/commit/b033ba281e0911070eaa9c9b11ebf5025434e04d))

## [0.13.0](https://github.com/y3owk1n/mimi/compare/v0.12.0...v0.13.0) (2026-09-10)


### Features

* **border:** draw a border under every window with the focused one in its own colour ([#223](https://github.com/y3owk1n/mimi/issues/223)) ([0aa5c15](https://github.com/y3owk1n/mimi/commit/0aa5c1593c15a11c9375ca0afcc5bd8e34b886e9))
* **permissions:** guide the user through Screen Recording at startup ([#225](https://github.com/y3owk1n/mimi/issues/225)) ([3b5b7d4](https://github.com/y3owk1n/mimi/commit/3b5b7d48a02e065ce6a9623654abea5cd8e1a51f))
* **tiling:** animate windows into the frames a layout returns ([#217](https://github.com/y3owk1n/mimi/issues/217)) ([c3b2651](https://github.com/y3owk1n/mimi/commit/c3b2651bac2ffc2fc5b1ad48e58e1959dfe97b88))
* **tiling:** float a window out of the strip example ([#212](https://github.com/y3owk1n/mimi/issues/212)) ([4cf537f](https://github.com/y3owk1n/mimi/commit/4cf537f57b7bd2d8e3a8b8d7fea1e4a12f21aaee))
* **tiling:** keep the layout running between passes and drop queued repeats ([#218](https://github.com/y3owk1n/mimi/issues/218)) ([7f1eb02](https://github.com/y3owk1n/mimi/commit/7f1eb02822bce53d0e8755a4679235dce392a31e))
* **tiling:** move a window up or down within a strip column ([#232](https://github.com/y3owk1n/mimi/issues/232)) ([0e86520](https://github.com/y3owk1n/mimi/commit/0e8652060e16a1bfcb8ade42ff03a72b7c9da7e4))
* **tiling:** open listed apps at a fixed place on the strip ([#216](https://github.com/y3owk1n/mimi/issues/216)) ([190deca](https://github.com/y3owk1n/mimi/commit/190deca1c97ac9760c49fa40be69a2972b20b37a))
* **tiling:** relayout on minimize and close, leave full-screen spaces alone ([#224](https://github.com/y3owk1n/mimi/issues/224)) ([ca32fc7](https://github.com/y3owk1n/mimi/commit/ca32fc7d92a366e9c696e688dd80435598eeb8b6))
* **tiling:** step and reverse the strip example's column width ([#211](https://github.com/y3owk1n/mimi/issues/211)) ([aeb8f0d](https://github.com/y3owk1n/mimi/commit/aeb8f0d25b7725e0f8ca7da076bbff3f5c16e542))


### Bug Fixes

* **border:** redraw a border on the space its window moved to ([#227](https://github.com/y3owk1n/mimi/issues/227)) ([9c9c5fd](https://github.com/y3owk1n/mimi/commit/9c9c5fda229e4b11a74da2a595686aebe243b0bb))
* **tiling:** do not take a full-screen switch for a drag ([#230](https://github.com/y3owk1n/mimi/issues/230)) ([97d3bee](https://github.com/y3owk1n/mimi/commit/97d3bee7b7198157d6a410c96cc515f5cdfc71ae))
* **tiling:** expel and reorder stacked strip windows by drag ([#233](https://github.com/y3owk1n/mimi/issues/233)) ([fbe18e2](https://github.com/y3owk1n/mimi/commit/fbe18e28a5e665f85fe46a0b569a50cc15712447))
* **tiling:** keep a strip column's neighbour in view past half width ([#208](https://github.com/y3owk1n/mimi/issues/208)) ([6ab0a5a](https://github.com/y3owk1n/mimi/commit/6ab0a5a86d683934fa7f61730719402de0465231))
* **tiling:** keep floating windows on top while the animation runs ([#220](https://github.com/y3owk1n/mimi/issues/220)) ([4b094a0](https://github.com/y3owk1n/mimi/commit/4b094a0a488d511e1686873fb3e49f7d3f40a6c7))
* **tiling:** leave focus on a floating window after a close in strip ([#229](https://github.com/y3owk1n/mimi/issues/229)) ([6cd62c0](https://github.com/y3owk1n/mimi/commit/6cd62c0b3cc4dec28060c7b197c59d0f95217f73))
* **tiling:** scroll edge columns whole and carry proxies across held scrolls ([#226](https://github.com/y3owk1n/mimi/issues/226)) ([3a96bc0](https://github.com/y3owk1n/mimi/commit/3a96bc0f33471f92c4fccfb5bdfece13594c7ea7))
* **tiling:** scroll the strip example in steps instead of whole columns ([#210](https://github.com/y3owk1n/mimi/issues/210)) ([0cf5c79](https://github.com/y3owk1n/mimi/commit/0cf5c791336e1c14b7e7558e0404a4292a4a2cda))
* **tiling:** scroll the strip while a floating window has focus ([#215](https://github.com/y3owk1n/mimi/issues/215)) ([f07d79d](https://github.com/y3owk1n/mimi/commit/f07d79d1678cae19225508721deef9601234a40c))
* **tiling:** take every animation layer down after a held scroll ([#228](https://github.com/y3owk1n/mimi/issues/228)) ([d9a01e0](https://github.com/y3owk1n/mimi/commit/d9a01e05a467120b83ba8e1fc7cadedfe4fd3ae5))


### Performance Improvements

* **tiling:** make animated navigation immediate ([#222](https://github.com/y3owk1n/mimi/issues/222)) ([8324c9a](https://github.com/y3owk1n/mimi/commit/8324c9a98c63e7fc6d23d42870bc13a87c018b4d))
* **tiling:** write frames per app at once and draw translucent proxies as seen ([#221](https://github.com/y3owk1n/mimi/issues/221)) ([a7c3e69](https://github.com/y3owk1n/mimi/commit/a7c3e690cc889430a7ffe6b2161fa5610fd1dd37))


### Documentation

* condense CONFIGURATION.md and CLI.md and explain the animation permission ([#219](https://github.com/y3owk1n/mimi/issues/219)) ([eb57b45](https://github.com/y3owk1n/mimi/commit/eb57b45169e88ae120ac2e6de1d4dfad71b9d83a))
* **tiling:** bring the tiling guide back in line with the code ([#231](https://github.com/y3owk1n/mimi/issues/231)) ([f0283ac](https://github.com/y3owk1n/mimi/commit/f0283ac74fe5517d4f69db186832c171e7a66319))
* **tiling:** correct the tiling guide against the engine ([#213](https://github.com/y3owk1n/mimi/issues/213)) ([0ac7874](https://github.com/y3owk1n/mimi/commit/0ac7874a4a698364674a5031e9288cc4b9a8c9a4))
* **tiling:** note what matters when picking a layout language ([#214](https://github.com/y3owk1n/mimi/issues/214)) ([c5e4a91](https://github.com/y3owk1n/mimi/commit/c5e4a916406306202a10ff9cf009e6deb6544731))

## [0.12.0](https://github.com/y3owk1n/mimi/compare/v0.11.1...v0.12.0) (2026-09-08)


### Features

* **tiling:** run a user-supplied layout program on window events ([#204](https://github.com/y3owk1n/mimi/issues/204)) ([379c425](https://github.com/y3owk1n/mimi/commit/379c425e741d086ffeb50f7aefcb4b0fac982ece))


### Bug Fixes

* **action,space:** raise the moved window after following it to a space ([#206](https://github.com/y3owk1n/mimi/issues/206)) ([3df2bf6](https://github.com/y3owk1n/mimi/commit/3df2bf6b3abe68b205834cecd41805df9e831ce7))

## [0.11.1](https://github.com/y3owk1n/mimi/compare/v0.11.0...v0.11.1) (2026-09-06)


### Bug Fixes

* **action,native:** open a window when focus_app reaches a windowless application ([#202](https://github.com/y3owk1n/mimi/issues/202)) ([a867531](https://github.com/y3owk1n/mimi/commit/a86753161d4ddfa214ab1c9c11477a7699442b15))

## [0.11.0](https://github.com/y3owk1n/mimi/compare/v0.10.1...v0.11.0) (2026-09-06)


### Features

* **action,cli:** add thirds presets and a --cycle flag that steps a half through them ([#196](https://github.com/y3owk1n/mimi/issues/196)) ([3f71b05](https://github.com/y3owk1n/mimi/commit/3f71b055089fbddc1729b78ecd9a90d384d4d14d))
* **action,cli:** follow a window to its new space with move_window_to_space --follow ([#193](https://github.com/y3owk1n/mimi/issues/193)) ([0c06822](https://github.com/y3owk1n/mimi/commit/0c068227827b9c8ae5700c72d548a97169f96e4c))
* **action,cli:** keep focus_window within the frontmost application with --same-app ([#197](https://github.com/y3owk1n/mimi/issues/197)) ([340622f](https://github.com/y3owk1n/mimi/commit/340622f3d239f7d5c7e4749a7aafe67f78abddad))
* **action,cli:** move the frontmost window to another display with move_window_to_display ([#194](https://github.com/y3owk1n/mimi/issues/194)) ([a90c40f](https://github.com/y3owk1n/mimi/commit/a90c40fd2448eae3968da94da35c6bf3258f3a5a))
* **action,native,cli:** bring an application to the front across spaces with focus_app ([#200](https://github.com/y3owk1n/mimi/issues/200)) ([26e5e41](https://github.com/y3owk1n/mimi/commit/26e5e419de6d79fa4c3379944b37bbb40e477af4))
* **cli,hooks:** add mimi query and pass the active space to workspace hooks ([#191](https://github.com/y3owk1n/mimi/issues/191)) ([399a4e0](https://github.com/y3owk1n/mimi/commit/399a4e03a0576b785a20e27937bc7cd632f2a740))
* **config,hooks:** filter workspace hooks by space and negate any hook filter with ! ([#199](https://github.com/y3owk1n/mimi/issues/199)) ([c04e2ed](https://github.com/y3owk1n/mimi/commit/c04e2ed58e9b046b10be98d04c3552f0f8f81847))


### Bug Fixes

* **action:** land a window moved across displays at the size it was asked for ([#195](https://github.com/y3owk1n/mimi/issues/195)) ([5a3e2ed](https://github.com/y3owk1n/mimi/commit/5a3e2ed92b690f194fed9e10772b9dcf1604fc06))

## [0.10.1](https://github.com/y3owk1n/mimi/compare/v0.10.0...v0.10.1) (2026-08-16)


### Bug Fixes

* **hooks:** quote event values substituted into hook commands ([#186](https://github.com/y3owk1n/mimi/issues/186)) ([1f289d4](https://github.com/y3owk1n/mimi/commit/1f289d4ebed5f924b00f56ff7e34c53803abb6e5))
* **native:** filter window resize/title events to real top-level windows ([#184](https://github.com/y3owk1n/mimi/issues/184)) ([f7751bb](https://github.com/y3owk1n/mimi/commit/f7751bb4b2b6d79601502411df26eaa543bd7069))
* **observe:** key the resize debounce on window id, not title ([#188](https://github.com/y3owk1n/mimi/issues/188)) ([b229d09](https://github.com/y3owk1n/mimi/commit/b229d09b70b73291f566ef9a8fc4822b18f00b82))


### Performance Improvements

* **native:** enumerate the window list once per space change ([#187](https://github.com/y3owk1n/mimi/issues/187)) ([0bcf5ae](https://github.com/y3owk1n/mimi/commit/0bcf5ae7c292ceca6ee489603d9977db0752a989))

## [0.10.0](https://github.com/y3owk1n/mimi/compare/v0.9.2...v0.10.0) (2026-08-15)


### Features

* **cli:** cancel the running command on Ctrl-C instead of only killing the process ([#182](https://github.com/y3owk1n/mimi/issues/182)) ([bee3ee7](https://github.com/y3owk1n/mimi/commit/bee3ee7f545d95f381d4897d4897d81832a1e406))
* **config,service:** let settings.service_path set the PATH the installed service runs with ([#167](https://github.com/y3owk1n/mimi/issues/167)) ([d1784ee](https://github.com/y3owk1n/mimi/commit/d1784eef962a2c9ba238fbc2e90582171fdbd3cd))
* **daemon,config:** report the restart-only settings a reload could not apply ([#149](https://github.com/y3owk1n/mimi/issues/149)) ([818d585](https://github.com/y3owk1n/mimi/commit/818d585a5e3d229773d030a4f00cc71e63cffec2))
* **daemon,service,cli:** keep the installed service's captured console logs bounded ([#168](https://github.com/y3owk1n/mimi/issues/168)) ([76117fe](https://github.com/y3owk1n/mimi/commit/76117fe659d16a6bd2f725613736d4b3ec5fd98e))
* **events,daemon:** count event-bus drops and log them on shutdown ([#111](https://github.com/y3owk1n/mimi/issues/111)) ([c5e5e7d](https://github.com/y3owk1n/mimi/commit/c5e5e7df70238d1e46b9b1f48fa948adcc41469a))
* **service,cli:** tell a running service apart from a merely loaded one ([#162](https://github.com/y3owk1n/mimi/issues/162)) ([c5e9c2f](https://github.com/y3owk1n/mimi/commit/c5e9c2fe12d88c4b132df1b197b37a9b075b4d90))
* **systray:** show the last config reload's outcome in the tray menu ([#151](https://github.com/y3owk1n/mimi/issues/151)) ([f48b6fe](https://github.com/y3owk1n/mimi/commit/f48b6fe901dab19f7f43d53a57bdce72dd3f23de))


### Bug Fixes

* **action,cli:** reject --margin and --no-margin given together ([#143](https://github.com/y3owk1n/mimi/issues/143)) ([b5c1aec](https://github.com/y3owk1n/mimi/commit/b5c1aecaf679ed30c9b2321611c7656f38e70d8b))
* **action,cli:** reject a negative --width or --height instead of ignoring it ([#110](https://github.com/y3owk1n/mimi/issues/110)) ([550dda6](https://github.com/y3owk1n/mimi/commit/550dda6f0e72c1fc44d780e2a22c697afc2f172a))
* **action,cli:** trim a resize preset name in the rule, not at the CLI ([#136](https://github.com/y3owk1n/mimi/issues/136)) ([7a97ed7](https://github.com/y3owk1n/mimi/commit/7a97ed71f675f834dc504bd18f11db570339bcd6))
* **action,ipc:** refresh the systray title on the direct-execution path too ([#100](https://github.com/y3owk1n/mimi/issues/100)) ([fb11325](https://github.com/y3owk1n/mimi/commit/fb11325dceed990879b4744e91e9fb564c91db3d))
* **cli:** count hooks of every kind in config validate ([#89](https://github.com/y3owk1n/mimi/issues/89)) ([c099358](https://github.com/y3owk1n/mimi/commit/c099358be0922142e69010dc0f05bc2a544f6f34))
* **cli:** print the usage block only when the command line was wrong ([#181](https://github.com/y3owk1n/mimi/issues/181)) ([e5d6918](https://github.com/y3owk1n/mimi/commit/e5d6918ecb8b1bad8853f8b673b6372213c89137))
* **cli:** resolve the default config path for every command ([#88](https://github.com/y3owk1n/mimi/issues/88)) ([9f09697](https://github.com/y3owk1n/mimi/commit/9f096978b7bbcde61bb31ddb001851332ed1b2f8))
* **config,cli,daemon:** reject unrecognised hook keys and unify hook validation errors ([#123](https://github.com/y3owk1n/mimi/issues/123)) ([544410e](https://github.com/y3owk1n/mimi/commit/544410e4b7cc322d7fb513d6ca8226e7025efa85))
* **config,observe,hooks,systray:** tolerate a nil logger in every constructor that accepts one ([#119](https://github.com/y3owk1n/mimi/issues/119)) ([a889ffb](https://github.com/y3owk1n/mimi/commit/a889ffb38f176e1be66fd57fd973eb4f5c248967))
* **config:** stop the watcher claiming a reload succeeded before it has ([#114](https://github.com/y3owk1n/mimi/issues/114)) ([6be2a62](https://github.com/y3owk1n/mimi/commit/6be2a62fc43636f91152968c98d69f8782c405c8))
* **daemon:** report a failed config reload identically on every trigger ([#104](https://github.com/y3owk1n/mimi/issues/104)) ([8b6679f](https://github.com/y3owk1n/mimi/commit/8b6679f173bc1cc510b4eb5a9952f33e70069803))
* **errors:** correct the IPC error code string and sync the documented list ([#115](https://github.com/y3owk1n/mimi/issues/115)) ([7ae5d00](https://github.com/y3owk1n/mimi/commit/7ae5d00afa6b19ad7edfb3523bcb5616f0763b38))
* **geometry:** give every flush window edge its full tiled margin ([#77](https://github.com/y3owk1n/mimi/issues/77)) ([2ad9ca1](https://github.com/y3owk1n/mimi/commit/2ad9ca16b6963e86d4c9fcb550299daa4bcd6f71))
* **geometry:** honor an explicit --anchor given alongside a resize preset ([#74](https://github.com/y3owk1n/mimi/issues/74)) ([ada0ba2](https://github.com/y3owk1n/mimi/commit/ada0ba2ed7a23db85d2fd023d667956d0141ccf8))
* **geometry:** keep the requested window size when margins would leave nothing ([#76](https://github.com/y3owk1n/mimi/issues/76)) ([b7f680a](https://github.com/y3owk1n/mimi/commit/b7f680a92faada9f4a2ff0e2fe9e6e346768dbbe))
* **hooks,observe:** stop logging hook commands and window titles at debug level ([#116](https://github.com/y3owk1n/mimi/issues/116)) ([62a44e8](https://github.com/y3owk1n/mimi/commit/62a44e8ca440ae47f864214d3f69ade812fe74c2))
* **hooks:** stop logging hook commands and failing hook output at the default log level ([#120](https://github.com/y3owk1n/mimi/issues/120)) ([45fde14](https://github.com/y3owk1n/mimi/commit/45fde14591c9f3b674c0280106fd24ac5fe48ba8))
* **ipc,cli:** detect a daemon on an older wire protocol and say so ([#135](https://github.com/y3owk1n/mimi/issues/135)) ([2dc8eee](https://github.com/y3owk1n/mimi/commit/2dc8eeedf1c63bea992f4c178d4b22323bf2227b))
* **logging:** honor log_format for the console encoder ([#87](https://github.com/y3owk1n/mimi/issues/87)) ([437c1fe](https://github.com/y3owk1n/mimi/commit/437c1fefa096f67733147fd3e28fa7c92536002c))
* **nix,daemon:** keep the module-installed service's captured console logs bounded ([#178](https://github.com/y3owk1n/mimi/issues/178)) ([c11ea3c](https://github.com/y3owk1n/mimi/commit/c11ea3c72dc4d483dba42905c55bc8571dfa289c))
* **paths:** return path unchanged when home directory is unresolvable ([#113](https://github.com/y3owk1n/mimi/issues/113)) ([f21c785](https://github.com/y3owk1n/mimi/commit/f21c785400b8147e84fd10bc418823d115504ad5))
* **service,cli:** fail services uninstall when a loaded service will not unload ([#163](https://github.com/y3owk1n/mimi/issues/163)) ([4c48a48](https://github.com/y3owk1n/mimi/commit/4c48a48adc8b936c3b292d1dff6ac3e3951cd124))
* **service,cli:** make services install replace a stale plist instead of refusing ([#159](https://github.com/y3owk1n/mimi/issues/159)) ([21c55be](https://github.com/y3owk1n/mimi/commit/21c55be9f5f4e9477ef61587ea0bedc032048126))
* **service,cli:** restart the service through launchd instead of a discarded stop ([#174](https://github.com/y3owk1n/mimi/issues/174)) ([e3df34f](https://github.com/y3owk1n/mimi/commit/e3df34f195e012aa3319172f2898e58cd78a67c8))
* **service,cli:** stop reading a launchctl that cannot run as a service that is not loaded ([#171](https://github.com/y3owk1n/mimi/issues/171)) ([e925922](https://github.com/y3owk1n/mimi/commit/e925922b6bf521dcab65ad656b6ba676db40e7d4))
* **service,cli:** wait for the old service to unload before loading the new plist ([#165](https://github.com/y3owk1n/mimi/issues/165)) ([b322a9f](https://github.com/y3owk1n/mimi/commit/b322a9fb049434dcd3476c55c8f8d99eb4a0b2fb))
* **service,cli:** write the installed service's console log beside log_file ([#121](https://github.com/y3owk1n/mimi/issues/121)) ([e9a3d30](https://github.com/y3owk1n/mimi/commit/e9a3d30a2fa0a9364249e9933abf955214a13d02))
* **service:** escape every value substituted into the launchd plist ([#176](https://github.com/y3owk1n/mimi/issues/176)) ([39f8297](https://github.com/y3owk1n/mimi/commit/39f82978d18599aa47f866b1fd1241d07c4fcf98))
* **service:** stop the install refusal naming installs it never checked for ([#180](https://github.com/y3owk1n/mimi/issues/180)) ([693669f](https://github.com/y3owk1n/mimi/commit/693669f3a4d61c01984e9e5b5ffd013ecec4b1f2))
* **service:** stop the installed plist mangling a path named after one of its placeholders ([#179](https://github.com/y3owk1n/mimi/issues/179)) ([00ea4fc](https://github.com/y3owk1n/mimi/commit/00ea4fc4b7dca7144963b2b6fba7347fda5ebf9b))
* **space,native:** restore space switching on macOS 27 ([#150](https://github.com/y3owk1n/mimi/issues/150)) ([8443800](https://github.com/y3owk1n/mimi/commit/8443800e3259bd19fcfdfd99ddd1ce0bb87578cf))
* **systray:** report a requested reload, not a completed one ([#148](https://github.com/y3owk1n/mimi/issues/148)) ([2521318](https://github.com/y3owk1n/mimi/commit/2521318464132097af970a9f58fb64a0776a2448))


### Documentation

* **architecture:** name both conditions that fall back to direct execution ([#141](https://github.com/y3owk1n/mimi/issues/141)) ([34fb1a6](https://github.com/y3owk1n/mimi/commit/34fb1a67f58d05a82836f9dc1313a5c3d803bfcf))
* record reinstall-only as a third reloadability ([#158](https://github.com/y3owk1n/mimi/issues/158)) ([b421fc1](https://github.com/y3owk1n/mimi/commit/b421fc1d09e3f239dce1be9002c72423410a73e8))
* record the domain glossary and the typed daemon wire decision ([995f6b7](https://github.com/y3owk1n/mimi/commit/995f6b78573a5374b7c3caa1b1bc2aaa5a8933a1))

## [0.9.2](https://github.com/y3owk1n/mimi/compare/v0.9.1...v0.9.2) (2026-07-16)


### Bug Fixes

* **action,space:** activate destination display after cross-display window move ([#51](https://github.com/y3owk1n/mimi/issues/51)) ([5026856](https://github.com/y3owk1n/mimi/commit/50268569167ed642fc7be5c3f286c1bc314e8c8d))
* **action,space:** add inter-swipe delays and more fixes ([#54](https://github.com/y3owk1n/mimi/issues/54)) ([4a8a7c9](https://github.com/y3owk1n/mimi/commit/4a8a7c92cd7074303e2a7ba02d227ab0ad5991ee))

## [0.9.1](https://github.com/y3owk1n/mimi/compare/v0.9.0...v0.9.1) (2026-06-30)


### Bug Fixes

* fix lint, fmt and test after bump deps ([#45](https://github.com/y3owk1n/mimi/issues/45)) ([8add429](https://github.com/y3owk1n/mimi/commit/8add429e154d1c016ebadb2c751b99b401e955e4))

## [0.9.0](https://github.com/y3owk1n/mimi/compare/v0.8.0...v0.9.0) (2026-06-14)


### Features

* **daemon:** make resize debounce duration configurable ([1409c14](https://github.com/y3owk1n/mimi/commit/1409c14f0bb1d3aefe7b135d00c418564b6de6b8))
* **status:** surface native event drop counter ([12dfca3](https://github.com/y3owk1n/mimi/commit/12dfca30557d9b58d06f615ed7874f106f091ac6))


### Bug Fixes

* **axobserver:** filter window create/destroy events to real top-level windows ([16679af](https://github.com/y3owk1n/mimi/commit/16679afd705abd0294a6bd24a7bb2665c5036bb1))
* **axobserver:** log AXObserverAddNotification errors via NSLog ([0612285](https://github.com/y3owk1n/mimi/commit/0612285c00d4b01afd53bda5ea5be430db50debe))
* **ipc:** bound actionCh send with timeout to prevent DoS ([7357630](https://github.com/y3owk1n/mimi/commit/7357630bf98e2c8bb47c34b5b34b314b150ebad7))
* **ipc:** close actionCh on shutdown to release action worker ([4daad38](https://github.com/y3owk1n/mimi/commit/4daad38e8a85a7ecfaa9e6e551fef0493f8ea898))
* **ipc:** recover from action worker panic so clients don't hang ([887c3d1](https://github.com/y3owk1n/mimi/commit/887c3d18c7367b70ca5c81af01074f9ab0b16855))
* **ipc:** use errors.Is(err, net.ErrClosed) instead of string match ([fe7231f](https://github.com/y3owk1n/mimi/commit/fe7231ff366d283a21eacdbe031444063964af31))
* **native:** log AXUIElementSetAttributeValue failures in MimiSetWindowFrame ([778795e](https://github.com/y3owk1n/mimi/commit/778795e3996b4bdda09149bc77ed0784c7d9b11c))
* **native:** release focusedWindow unconditionally in window collector ([04b6187](https://github.com/y3owk1n/mimi/commit/04b6187f4309615ca8e0e1abd5901a5c1c656bd5))
* **native:** use [NSRunningApplication activateWithOptions:0] in window focus ([4b33193](https://github.com/y3owk1n/mimi/commit/4b33193308b56c651afd2176f95fd4cf3fa5e23c))
* **nix:** ensure default config path is correct ([d8d7af2](https://github.com/y3owk1n/mimi/commit/d8d7af2d6a518a56a1ba9ec3a4a89f8c88bd5440))
* **workspace:** only fire workspace_changed from NSWorkspaceActiveSpaceDidChangeNotification ([ea8791d](https://github.com/y3owk1n/mimi/commit/ea8791d33f03588bbfd5cd06a289e494a5e887ac))


### Performance Improvements

* **bus:** skip sends for events with no matching hooks ([9b3cdaf](https://github.com/y3owk1n/mimi/commit/9b3cdafef49c10c6e3fffe6135278ba879c36bad))
* **config:** use resettable timer in config watcher ([c8e1b19](https://github.com/y3owk1n/mimi/commit/c8e1b196e6a92f085c86d93e2a98664787f420d7))
* **focus:** return focused window index from native enumeration ([00749fd](https://github.com/y3owk1n/mimi/commit/00749fd481b756f044f1298064a422f3b15b15e3))
* **hooks:** avoid per-event env map in variable substitution ([76d6f5d](https://github.com/y3owk1n/mimi/commit/76d6f5d50afbb096e17ca95e96dafbb587993528))
* **hooks:** cap hook output capture at 64 KiB ([e435af5](https://github.com/y3owk1n/mimi/commit/e435af537246c9ff11e2ef5abd105691e52a7521))
* **hooks:** precompile app/bundle glob regexes ([2539b0d](https://github.com/y3owk1n/mimi/commit/2539b0d3c7c265a0b87f4fedcc276234e7cd7651))
* **hooks:** precompute os.Environ() once in executor ([224fa86](https://github.com/y3owk1n/mimi/commit/224fa86b482a89f51eede91582ec3e98cf3a5cfe))


### Documentation

* nicer installation guide ([6e08830](https://github.com/y3owk1n/mimi/commit/6e08830b265627999387976a652047c1eb5b5fa7))

## [0.8.0](https://github.com/y3owk1n/mimi/compare/v0.7.0...v0.8.0) (2026-06-11)


### Features

* **action:** add directional to `focus_window` ([#42](https://github.com/y3owk1n/mimi/issues/42)) ([c46f0d6](https://github.com/y3owk1n/mimi/commit/c46f0d69682314bf787c50afd44688a5b0dd8a7c))

## [0.7.0](https://github.com/y3owk1n/mimi/compare/v0.6.0...v0.7.0) (2026-06-09)


### Features

* **cli:** add `resize_window` action ([#36](https://github.com/y3owk1n/mimi/issues/36)) ([4358ffd](https://github.com/y3owk1n/mimi/commit/4358ffd9812dee698ec3d3698a07cd51748b1cc9))


### Bug Fixes

* ensure correct swipe count for space switch in multi display setup ([#40](https://github.com/y3owk1n/mimi/issues/40)) ([dba9acb](https://github.com/y3owk1n/mimi/commit/dba9acb12e14cc019a624c1a407d372d1a8172a8))
* proper `resize_window` coordinate conversion ([#39](https://github.com/y3owk1n/mimi/issues/39)) ([7bc84eb](https://github.com/y3owk1n/mimi/commit/7bc84eb0b307b5ddbe4cf24492f3c5691d9a6594))
* update menubar space number when switching between displays ([#41](https://github.com/y3owk1n/mimi/issues/41)) ([ec88968](https://github.com/y3owk1n/mimi/commit/ec88968c91d2ad5f326148153bb71ff4d1cd1ed9))

## [0.6.0](https://github.com/y3owk1n/mimi/compare/v0.5.0...v0.6.0) (2026-06-08)


### Features

* add `next/prev` cycle with wrapping to space related commands ([#34](https://github.com/y3owk1n/mimi/issues/34)) ([8ae6620](https://github.com/y3owk1n/mimi/commit/8ae6620866dc73ea0795379dde839da5b33d1c37))
* **hook:** add `application` lifecycle hooks ([#32](https://github.com/y3owk1n/mimi/issues/32)) ([d401641](https://github.com/y3owk1n/mimi/commit/d401641b11faedf290b07bcdbe86a4acc1267bef))


### Bug Fixes

* show restart prompt after granting accessibility permission ([#35](https://github.com/y3owk1n/mimi/issues/35)) ([ccc1314](https://github.com/y3owk1n/mimi/commit/ccc131496057a3f84052e7e1853970a9466ca7f2))

## [0.5.0](https://github.com/y3owk1n/mimi/compare/v0.4.0...v0.5.0) (2026-06-07)


### Features

* add IPC subsystem and event-driven workspace title ([#27](https://github.com/y3owk1n/mimi/issues/27)) ([fdd209b](https://github.com/y3owk1n/mimi/commit/fdd209b847defb39cbc948edf3c64bda4275a608))
* changes scope of this project to space and window utility ([#25](https://github.com/y3owk1n/mimi/issues/25)) ([6d790ff](https://github.com/y3owk1n/mimi/commit/6d790ff2882e2ab619bd05683a0dfceaf613868a))


### Performance Improvements

* reduce polling overhead, fix event loss and timer races, consolidate duplicated utilities ([#28](https://github.com/y3owk1n/mimi/issues/28)) ([e96befe](https://github.com/y3owk1n/mimi/commit/e96befe8801d2ab36c07ff1d7511b2e2d1f53a07))

## [0.4.0](https://github.com/y3owk1n/mimi/compare/v0.3.1...v0.4.0) (2026-06-05)


### Features

* **event:** add `on_window_resize` observer ([#22](https://github.com/y3owk1n/mimi/issues/22)) ([7c3c7bf](https://github.com/y3owk1n/mimi/commit/7c3c7bfb1d272d4cb44bdab1d9520c51faf936ab))

## [0.3.1](https://github.com/y3owk1n/mimi/compare/v0.3.0...v0.3.1) (2026-06-03)


### Bug Fixes

* cleaner logging ([#20](https://github.com/y3owk1n/mimi/issues/20)) ([4c6c300](https://github.com/y3owk1n/mimi/commit/4c6c300cb94e2d23bd0eafd310235cd4c2776c2a))
* ensure default-config is empty ([50a69e4](https://github.com/y3owk1n/mimi/commit/50a69e4c6a2f0c3b05414355580692788aa2698d))
* **observers:** resolve window focus observer registration regression ([#21](https://github.com/y3owk1n/mimi/issues/21)) ([ff63df8](https://github.com/y3owk1n/mimi/commit/ff63df8be2fcbfa4a8b19f91d80dc4f282538a2a))
* only run the observers if defined ([#18](https://github.com/y3owk1n/mimi/issues/18)) ([13c0f3d](https://github.com/y3owk1n/mimi/commit/13c0f3d012647ed3549285b18e273842ee9fd476))

## [0.3.0](https://github.com/y3owk1n/mimi/compare/v0.2.0...v0.3.0) (2026-06-03)


### Features

* add simple workspace number for systray ([#15](https://github.com/y3owk1n/mimi/issues/15)) ([f3e3e6e](https://github.com/y3owk1n/mimi/commit/f3e3e6ebd0bf826e1b45cae22917a8399bba28da))


### Bug Fixes

* **nix:** set PATH for launchd agent hooks ([#16](https://github.com/y3owk1n/mimi/issues/16)) ([5aeac04](https://github.com/y3owk1n/mimi/commit/5aeac0436ccf281ed99c346eec91a8aca3e62551))
* run permission alerts on main thread + headless Cocoa loop without systray ([#13](https://github.com/y3owk1n/mimi/issues/13)) ([676ae2d](https://github.com/y3owk1n/mimi/commit/676ae2daf2d15a1339c9372badf21be4ff7de8fb))

## [0.2.0](https://github.com/y3owk1n/mimi/compare/v0.1.0...v0.2.0) (2026-06-01)


### Features

* add accesibility prompt flow with tcc reset ([#7](https://github.com/y3owk1n/mimi/issues/7)) ([522df04](https://github.com/y3owk1n/mimi/commit/522df0422a2b2f14489720e779b78e7138ff1c8e))
* add config init prompt on startup ([#8](https://github.com/y3owk1n/mimi/issues/8)) ([ab94093](https://github.com/y3owk1n/mimi/commit/ab940939e54a4407bd078639c483303082698013))
* add systray menubar ([#9](https://github.com/y3owk1n/mimi/issues/9)) ([64653f7](https://github.com/y3owk1n/mimi/commit/64653f79af8ba55e0fd4886dbd01bf5355ed3a52))


### Bug Fixes

* **nix:** wrong launch command ([17001fb](https://github.com/y3owk1n/mimi/commit/17001fb408a8d396306d8135b78b1e7482dce823))
* optimise memory allocation and prevent leak ([#12](https://github.com/y3owk1n/mimi/issues/12)) ([7afd71c](https://github.com/y3owk1n/mimi/commit/7afd71cda72030e150e637908be49f9fb857b742))

## [0.1.0](https://github.com/y3owk1n/mimi/compare/v0.0.0...v0.1.0) (2026-06-01)


### Features

* add more events ([f1511ba](https://github.com/y3owk1n/mimi/commit/f1511ba4350a4d3cd027dc9c8bf08dfff4d93351))
* add nix packages ([c876c70](https://github.com/y3owk1n/mimi/commit/c876c70d5eed1f4309485492f76c2e49f34f17d0))
* **cli:** support `--config` flag for `start` command ([aa16bdd](https://github.com/y3owk1n/mimi/commit/aa16bddb2490cabeb42b8e75d8a31325a7d97216))
* generate manpages ([03baad8](https://github.com/y3owk1n/mimi/commit/03baad8a60523735b65db8099526c88cc0ffcb99))
* initial implementation ([6b0447a](https://github.com/y3owk1n/mimi/commit/6b0447a5f29f136855765fdc5152558411a9d365))
* **logger:** use `zap` and `lumberjact` for logging ([43fe508](https://github.com/y3owk1n/mimi/commit/43fe508566314eb67463053cd9a99d49348deb8b))


### Bug Fixes

* embed default config ([1bf15f5](https://github.com/y3owk1n/mimi/commit/1bf15f52a7415a382a6f7bf1523c4c7d6412db54))
* **event.workspace:** use polling method and expose window info ([e5a6711](https://github.com/y3owk1n/mimi/commit/e5a6711a2ac93da3724476e018f53b79fd90dc3f))
* formatting and linting ([5b8b8de](https://github.com/y3owk1n/mimi/commit/5b8b8de0e2b8b33bba1dc264736cc64aced8d34b))
* **hooks:** ensure replacing event vars ([1659049](https://github.com/y3owk1n/mimi/commit/16590499cec8c615f2625bd91d77efc11699d2fa))
* properly cast `char *` ([493de46](https://github.com/y3owk1n/mimi/commit/493de46576233bf8fc76b2b1e7ddbf17aded13da))
* threading, memory leak, and correctness fixes ([#5](https://github.com/y3owk1n/mimi/issues/5)) ([494bc03](https://github.com/y3owk1n/mimi/commit/494bc03b20e94779ea8804b26d31145043077c90))


### Documentation

* improve installation ([224ffc6](https://github.com/y3owk1n/mimi/commit/224ffc6907da68624fba9e02e4c1148bba490741))
* init simple docs ([da24d2c](https://github.com/y3owk1n/mimi/commit/da24d2cd2f711666f6c66c3702dc97c7ac376ff8))
