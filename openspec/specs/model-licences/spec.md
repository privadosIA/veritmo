# model-licences Specification

## Purpose
A model whose licence has conditions (territory, use or output restrictions, a revenue cap) is never installed, offered or chosen for the person without those conditions being shown and, where the licence asks for it, explicitly accepted; every model of the catalog has its licence read and written down.

## Requirements
### Requirement: MiniMax H3 is installed and used only after its licence is accepted

Installing or running a MiniMax H3 model SHALL require the explicit acceptance `minimax-h3-community`, recorded on the server, given after the licence's
territory restriction (the EU, the UK, South Korea and the US excluded without a licence from MiniMax) and its link and request form are shown.
Without it the install, the download and any project or run that names an H3 engine SHALL be refused with the reason.

#### Scenario: Setup without acceptance
- **WHEN** the person selects MiniMax H3 in the setup and does not accept its licence
- **THEN** H3 is not installed and the page says why

#### Scenario: Project naming H3
- **WHEN** a project with `engine: minimax-h3` is validated on a server where the H3 licence was not accepted
- **THEN** it is refused with the reason and the link

### Requirement: Nothing picks H3 for the person

H3 SHALL never be preselected, and easy mode, the planner and the extend tool SHALL choose an H3 engine only when H3 is installed and its licence
accepted; otherwise they SHALL choose another engine and say so. The machine tiers SHALL NOT have H3 among their anchors.

#### Scenario: Easy mode on a 16 GB card without H3 accepted
- **WHEN** easy mode plans a video on a 16 GB card where H3 is not accepted
- **THEN** it chooses Wan or LTX and the plan says H3 was left out for its licence

### Requirement: Licences with territory or output restrictions are said where the model appears

Every model whose licence restricts territory or the use of its outputs SHALL show that restriction, in plain words with a link, in the capability
table, the setup and the documentation, and `docs/MODEL_LICENCES.md` SHALL list the licence of every model the catalog offers.

#### Scenario: The acceptance carries the licence's terms
- **WHEN** the person is asked to accept `minimax-h3-community` in the setup, a download or the Models screen
- **THEN** the text shows the H3 Community License, its Acceptable Use Policy and the territory restriction with the request form's link, and
  accepting records all three with the licence version

#### Scenario: A misuse can be reported
- **WHEN** someone wants to report a misuse of H3 made with Veritmo
- **THEN** the H3 notice links to `SECURITY.md`'s "Reporting misuse" and the issue template

#### Scenario: Capability table row
- **WHEN** `veritmo machine` lists MiniMax H3
- **THEN** its reason or note says it is not licensed in the EU, the UK, South Korea or the US without a licence from MiniMax
