import subprocess
import json
import os
import requests
import base64
import time
import urllib.parse

analysisStatus = "FOUND" # "NOTFOUND" | "SUSPECTFOUND"
max_results = 2
dedupliate_culprit = True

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
    seen_culprit = {} #  review_url:bisectionID
    for analysis in out["analyses"]:
      # deduplicate culprit 
      if dedupliate_culprit and "culprit" in analysis:
         culprit_url = analysis["culprit"]["reviewUrl"]
         if culprit_url in seen_culprit:
           print(f'skipping bisection {analysis["analysisId"]} because culprit {culprit_url} is seen in {seen_culprit[culprit_url]}')
           continue
         seen_culprit[culprit_url] = analysis["analysisId"]
      # check status
      if analysis['status'] == analysisStatus:
        print(f'processing bisection: {analysis["analysisId"]}...')
        result_count += 1
        # create directy 
        start_hash = analysis["startCommit"]["id"]
        end_hash = analysis["endCommit"]["id"]

        # dump failure log 

        # dump bisection results 
        with open(makeFile(analysis["analysisId"], "bisection.json"), "w+") as f:
            s =json.dumps(analysis, indent=4, sort_keys=True)
            f.write(s)
        # dump commits 
        with open(makeFile(analysis["analysisId"], "commits.json"), "w+") as f:
            # call gitiles 
            commitDesc = requests.get(f'https://chromium.googlesource.com/chromium/src/+log/{start_hash}..{end_hash}?format=JSON&name-status=1')
            print(commitDesc.status_code)
            my_json = commitDesc.content.decode('utf8').replace("'", '"').replace(")]}\"","")
            data = json.loads(my_json)
            s =json.dumps(data, indent=4, sort_keys=True)
            f.write(s)
        # dump commit diffs 
        for commit in analysis["nthSectionResult"]["blameList"]["commits"]:
            commitHash  = commit["commit"]
            with open(makeFile(analysis["analysisId"], f'diff-{commitHash}'), "w+") as f:
              # call gitiles 
              while True:
                time.sleep(0.1)
                diff = requests.get(f'https://chromium.googlesource.com/chromium/src/+/{commitHash}^!?format=TEXT')
                # decode
                if "RESOURCE_EXHAUSTED" in str(diff.content):
                  print("RESOURCE_EXHAUSTED, sleep 1 sec...")
                  time.sleep(1) 
                else:
                   break
              decoded = base64.b64decode(diff.content, validate=False)
              f.write(decoded.decode('utf-8'))
              

    if page_token == "":
       break 
  print(f"write {result_count} bisection analyses")


# def fetchLogLines(buildId, testId):
#     out = subprocess.run(["prpc", "call", "results.api.cr.dev", "luci.resultdb.v1.ResultDB.ListArtifactLines"],
#                   input=  json.dumps({
#                     "parent": f'invocations/build-{buildId}/tests/{urllib.parse.quote(testId, safe='')}/results/{RESULT_ID}/artifacts/{ARTIFACT_ID}'                
#                     }),
#                     capture_output=True, text=True)
#     return json.loads(out.stdout)

def fetchTestResult():
   pass
   

def makeFile(analysisID, name):
      filename = f'bisections2/{analysisID}/{name}'
      my_local_file = os.path.join(os.path.dirname(__file__), filename)
      os.makedirs(os.path.dirname(my_local_file), exist_ok=True)
      return filename

main()