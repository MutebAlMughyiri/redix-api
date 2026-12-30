// A report laid out in parts (redix-api #232 step 7): every page of each part, in order, as its part printed it, its number included. The API
// writes the parts' files and their page counts to data.json; this only places them, one to a page.
#let data = json("data.json")
#set page(paper: "a4", margin: 0pt)
#for part in data.parts {
  for number in range(1, part.pages + 1) {
    image(part.file, page: number, width: 100%, height: 100%)
  }
}
