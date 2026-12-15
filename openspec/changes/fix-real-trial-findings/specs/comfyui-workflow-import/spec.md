## ADDED Requirements

### Requirement: An LTX image-to-video workflow that prepares its picture asks for it

A workflow that loads a picture, prepares it with `ResizeImageMaskNode` or `ResizeImagesByLongerEdge`, and feeds it to `LTXVImgToVideoInplace` (or
`LTXVImgToVideo`) SHALL be translated as an LTX image-to-video scene whose start picture is an input the person is asked for. The translated prompt
SHALL be in the answer of opening the file. The preparing nodes SHALL be listed among what will differ, not as untranslated.

#### Scenario: The real LTX 2.3 workflow
- **WHEN** a PNG whose graph is the LTX 2.3 image-to-video workflow with `ResizeImagesByLongerEdge` and `LTXVImgToVideoInplace` is opened
- **THEN** the answer asks for one start picture, names the LTX family and its models, and carries the clip's prompt

#### Scenario: Other workflows
- **WHEN** the existing golden workflows are translated
- **THEN** their results are unchanged
