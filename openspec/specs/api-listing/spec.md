# api-listing Specification

## Purpose
The parameters every list of the API accepts and what it answers with them, so that a client pages, sorts and searches every entity the same way, without changing what the lists answer today.

## Requirements

### Requirement: A list answers as before without parameters

A list of the API that existed before this capability SHALL answer, when it is asked with none of `limit`, `offset`, `sort` and `q`, the same body it answered before: the same shape, the same items and the same order.

#### Scenario: A client that sends nothing

- **WHEN** a list is asked for with no parameters
- **THEN** the answer is the one of before

### Requirement: A list can be paged

A list that says in the contract that it can be paged SHALL accept `limit` (1 to 500) and `offset` (0 or more): it answers at most `limit` items starting at `offset`, in the same body shape, with the header `X-Total-Count` holding how many items match in all and a `Link` header with `rel="next"` and `rel="prev"` when there are such pages. `offset` without `limit` SHALL use a `limit` of 100. A `limit` or an `offset` that is not a number in range SHALL be `400` naming the parameter and the range.

#### Scenario: The second page

- **WHEN** a list of 250 items is asked with `limit=100&offset=100`
- **THEN** the answer has items 101 to 200, `X-Total-Count: 250` and a `Link` header with the next and the previous page

#### Scenario: Beyond the end

- **WHEN** `offset` is greater than the number of items
- **THEN** the answer is `200` with an empty list and the total

#### Scenario: A bad limit

- **WHEN** `limit=0` or `limit=abc` is sent
- **THEN** the answer is `400` naming `limit` and its range

### Requirement: A list can be sorted and searched

A list that can be paged SHALL accept `sort`, the name of one of the fields the contract lists for it, with a `-` before it for descending order, and `q`, a text searched without regard to case in the text fields the contract lists for it. Without `sort` the order SHALL be the one the list has today. A field the contract does not list SHALL be `400` naming the fields that can be used. The filters a list already has SHALL keep working and combine with `q`, `sort`, `limit` and `offset`.

#### Scenario: Newest first

- **WHEN** a list is asked with `sort=-created_at`
- **THEN** the items come newest first

#### Scenario: A search

- **WHEN** a list is asked with `q=neon`
- **THEN** only the items whose listed text fields contain `neon`, in any case, come back and `X-Total-Count` counts them

#### Scenario: A field that cannot be sorted by

- **WHEN** `sort=password` is sent
- **THEN** the answer is `400` and names the fields that can be used

### Requirement: A project with a story has the kind story

`GET /api/projects` and `GET /api/storage` SHALL answer `kind: "story"` for an ordinary project that has a story (the film made from a story, see `story-film`) and SHALL NOT answer it for one that has none. The kind SHALL be derived, never written by a request: it SHALL appear when the story is made or when a package that brings one is imported, and SHALL go when the story is thrown away or the project is deleted. A project with a story SHALL otherwise stay an ordinary one (its `client`, `mode` and listing rules do not change). A listing SHALL NOT read the project's folder to say it.

#### Scenario: A story is started
- **WHEN** `POST /api/projects/{id}/story` has written a story in a video project
- **THEN** `GET /api/projects` lists it with `kind: "story"` and `client` as before

#### Scenario: Starting over
- **WHEN** `DELETE /api/projects/{id}/story` is sent
- **THEN** the project is listed with no `kind`

#### Scenario: A package with a story
- **WHEN** a package with `story/story.json` is imported
- **THEN** the project is listed with `kind: "story"`

#### Scenario: The kind is kept
- **WHEN** a project with a story has its definition saved again (`PUT /api/projects/{id}`, the scenes the story wrote, a new version), is exported as a package and imported again, or the server is restarted
- **THEN** it is still listed with `kind: "story"` (the imported project as well), and it goes only when the story is thrown away

#### Scenario: A duplicate
- **WHEN** a project with a story is duplicated (its `story/` folder is not copied)
- **THEN** the duplicate has no story and no `kind`

#### Scenario: A project from before this change
- **WHEN** the server starts with a project whose folder has `story/story.json` and whose record does not say so
- **THEN** it is listed with `kind: "story"` after the start

### Requirement: Projects can be filtered by kind

`GET /api/projects` SHALL accept `kind=` with a comma list of `story`, `generation`, `image_edit`, `video_edit` and `model_generation`, and SHALL keep only the projects of those kinds (a project of any of them, so the list is an OR); a managed kind SHALL include the managed projects without `managed=include`. It SHALL combine with `client=`, `q` and paging as a filter (AND) and `X-Total-Count` SHALL count the filtered list. A value that is none of them SHALL be `400` and name the valid ones.

#### Scenario: Only the stories
- **WHEN** `GET /api/projects?kind=story` is sent
- **THEN** only projects with a story are listed, and `X-Total-Count` is their number

#### Scenario: Stories of one dashboard
- **WHEN** `GET /api/projects?kind=story&client=dashboard-full` is sent
- **THEN** only the stories whose client is `dashboard-full` are listed

#### Scenario: An unknown kind
- **WHEN** `GET /api/projects?kind=film` is sent
- **THEN** the answer is `400` naming `story`, `generation`, `image_edit`, `video_edit` and `model_generation`
