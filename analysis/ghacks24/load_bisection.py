import subprocess
import json
import os
import requests


analysisStatus = "FOUND" # "NOTFOUND" | "SUSPECTFOUND"
max_results = 100

def main():
  page_token = ""
  result_count = 0
  while result_count < max_results:
    out = subprocess.run(["prpc", "call", "luci-bisection.appspot.com", "luci.bisection.v1.Analyses.ListTestAnalyses"],
                  input=  json.dumps({
                    "project": "chromium",
                      "pageToken": page_token
                    }),
                    capture_output=True, text=True)
    out = json.loads(out.stdout)
    page_token = out["nextPageToken"]
    print(page_token)
    for analysis in out["analyses"]:
      if analysis['status'] == "FOUND":
        result_count += 1
        # create directy 
        start_hash = analysis["startCommit"]["id"]
        end_hash = analysis["endCommit"]["id"]

        # dump bisection results 
        with open(makeFile(analysis["analysisId"], "bisection.json"), "w+") as f:
            s =json.dumps(analysis, indent=4, sort_keys=True)
            f.write(s)
        # dump commits 
        with open(makeFile(analysis["analysisId"], "commits.json"), "w+") as f:
            # call gitiles 
            commitDesc = requests.get(f'https://chromium.googlesource.com/chromium/src/+log/{start_hash}..{end_hash}?format=JSON&name-status=1')
            my_json = commitDesc.content.decode('utf8').replace("'", '"').replace(")]}\"","")
            data = json.loads(my_json)
            s =json.dumps(data, indent=4, sort_keys=True)
            f.write(s)
    if page_token == "":
       break 
  print(f"write {result_count} bisection analyses")

def makeFile(analysisID, name):
      filename = f'bisections2/{analysisID}/{name}'
      my_local_file = os.path.join(os.path.dirname(__file__), filename)
      os.makedirs(os.path.dirname(my_local_file), exist_ok=True)
      return filename

main()