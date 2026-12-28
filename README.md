# <!-- Home -->

[![DockSTARTer2](docs/assets/logo.png)](https://dockstarter.com)

[![Supporters on Open Collective](https://img.shields.io/opencollective/all/DockSTARTer.svg?style=flat-square&color=607D8B&logo=opencollective&logoColor=white)](#supporters)
[![Discord chat](https://img.shields.io/discord/477959324183035936.svg?style=flat-square&color=607D8B&logo=discord&logoColor=white)](https://dockstarter.com/discord)
[![GitHub contributors](https://img.shields.io/github/contributors/GhostWriters/DockSTARTer2.svg?style=flat-square&color=607D8B&logo=github&logoColor=white)](https://github.com/GhostWriters/DockSTARTer2/graphs/contributors)
[![GitHub last commit main](https://img.shields.io/github/last-commit/GhostWriters/DockSTARTer2/main.svg?style=flat-square&color=607D8B&logo=github&logoColor=white&label=code%20committed)](https://github.com/GhostWriters/DockSTARTer2/commits/main)
[![GitHub license](https://img.shields.io/github/license/GhostWriters/DockSTARTer2.svg?style=flat-square&color=607D8B&logo=github&logoColor=white)](https://github.com/GhostWriters/DockSTARTer2/blob/main/LICENSE)
[![GitHub Workflow Status](https://img.shields.io/github/actions/workflow/status/GhostWriters/DockSTARTer2/test.yml?style=flat-square&color=607D8B&logo=github&logoColor=white&branch=main)](https://github.com/GhostWriters/DockSTARTer2/actions?query=workflow%3ATest+branch%3Amain)

The main goal of DockSTARTer2 is to make it quick and easy to get up and running with Docker.

You may choose to rely on DockSTARTer2 for various changes to your Docker system or use DockSTARTer2 as a stepping stone and learn to do more advanced configurations.

## What You Can Do

- [Choose from more than 180 apps](https://dockstarter.com/basics/choosing-apps/), and add any number of instances of each
- [Change their settings](https://dockstarter.com/basics/editing-variables/) in an editor that explains them and suggests values
- Start, stop and update your apps [from the menus](https://dockstarter.com/basics/menus/), with the keyboard or the mouse, or [with commands](https://dockstarter.com/basics/command-line-usage/)
- [Open the menus from another computer](https://dockstarter.com/advanced/server/) or a phone, with the built-in web and SSH server
- [Change how the menus look](https://dockstarter.com/basics/appearance/) with themes and tints, or make your own

![Main Menu](docs/assets/menu_main.png "Main Menu")

![App Select](docs/assets/menu_app_select.png "App Select")

![Variable Editor](docs/assets/menu_config_vars.png "Variable Editor")

![Value Prompt](docs/assets/menu_value_prompt.png "Value Prompt")

![Command Line Interface](docs/assets/command_help.png "Command Line Interface")

## Getting Started

### System Requirements

- You must be running a [supported platform](https://docs.docker.com/engine/install/) or an operating system based on a supported platform.
- You must be logged in as a non-root user with sudo permissions.
- The only dependency is a working Docker install. `sh` and `curl` or `wget` are needed only to fetch and run the install script.

### One Time Setup (required)

If Docker isn't installed yet, start with [Installing Docker](https://dockstarter.com/docker/). It has the commands for each system.

Then install DockSTARTer2:

```bash
sh -c "$(curl -fsSL https://getv2.dockstarter.com)"
sudo reboot
```

### Running DockSTARTer2

```bash
ds2
```

To run DockSTARTer2, use the command above. You should now see the main menu from the screenshots. Select `Configuration` and then `Full Setup`, and you will be guided through your settings and selecting apps. After that, select `Start All Applications`.

> Note: On macOS, run it in the Terminal app on the desktop the first time. A dialog asks for access to your keychain: type your macOS login password, and click **Always Allow**.

See our [documentation](https://dockstarter.com/introduction/) for more detailed information.

## Support

[![Discord chat](https://img.shields.io/discord/477959324183035936.svg?style=flat-square&color=607D8B&logo=discord)](https://dockstarter.com/discord)

Click the chat badge to join us on Discord for support!

[Feature Request](https://github.com/GhostWriters/DockSTARTer2/issues/new?template=feature-request.md) | [Bug Report](https://github.com/GhostWriters/DockSTARTer2/issues/new?template=bug_report.md)

Additional information can be found on our [Support Page](https://dockstarter.com/basics/support/).

## Contributing

Want to help develop DockSTARTer2? Check out our [contributing guidelines](https://github.com/GhostWriters/DockSTARTer2/blob/main/.github/CONTRIBUTING.md) and [code of conduct](https://github.com/GhostWriters/DockSTARTer2/blob/main/.github/CODE_OF_CONDUCT.md).

### Contributors

[![GitHub contributors](https://img.shields.io/github/contributors/GhostWriters/DockSTARTer2.svg?style=flat-square&color=607D8B)](https://github.com/GhostWriters/DockSTARTer2/graphs/contributors)

This project exists thanks to all the people who contribute.
[![GitHub contributors](https://opencollective.com/DockSTARTer/contributors.svg?button=false)](https://github.com/GhostWriters/DockSTARTer2/graphs/contributors)

## Supporters

Support the project by donating on [Open Collective](https://opencollective.com/DockSTARTer#donation).

### Backers

[![Backers on Open Collective](https://img.shields.io/opencollective/tier/DockSTARTer/7408.svg?style=flat-square&color=607D8B&label=backers)](https://opencollective.com/DockSTARTer#backer)

Thank you to all our backers! [Become a backer](https://opencollective.com/DockSTARTer#backer).

[![Backers on Open Collective](https://opencollective.com/DockSTARTer/tiers/backer.svg)](https://opencollective.com/DockSTARTer#backers)

### Sponsors

[![Sponsors on Open Collective](https://img.shields.io/opencollective/tier/DockSTARTer/7409.svg?style=flat-square&color=607D8B&label=sponsors)](https://opencollective.com/DockSTARTer#sponsor)

Support this project by becoming a sponsor. Your logo will show up here with a link to your website. [Become a sponsor](https://opencollective.com/DockSTARTer#sponsor).

[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/0/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/0/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/1/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/1/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/2/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/2/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/3/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/3/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/4/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/4/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/5/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/5/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/6/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/6/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/7/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/7/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/8/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/8/website)
[![Sponsors on Open Collective](https://opencollective.com/DockSTARTer/tiers/sponsor/9/avatar.svg)](https://opencollective.com/DockSTARTer/tiers/sponsor/9/website)

## Special Thanks

- [SmartHomeBeginner.com](https://www.smarthomebeginner.com) for creating [AtoMiC-ToolKit](https://github.com/htpcBeginner/AtoMiC-ToolKit) that served as this project's primary inspiration, and later [this](https://www.smarthomebeginner.com/docker-home-media-server-2018-basic/) guide that provided some initial direction with Docker.
- [LinuxServer.io](https://www.linuxserver.io) for maintaining most Docker images used in this project.
