// Copyright 2022 Mojo-lang.org
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

/// the body attribute indicating the field in struct is mapping to http body for request or response
attribute body: Bool

attribute query: String

attribute style: String

attribute header: TemplateHeader

attribute fragment: TemplateString

/// Values marked sensitive, including nested fields, must travel in a request body.
attribute sensitive: Bool
