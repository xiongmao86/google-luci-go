import subprocess
import json
import os
import requests
import base64
import time
import urllib.parse

analysisStatus = "FOUND" # "NOTFOUND" | "SUSPECTFOUND"
max_results = 1
dedupliate_culprit = True
enable_diff = False
only_first_test = True

def main():
  page_token = ""
  result_count = 0
  while result_count < max_results:
    out = subprocess.run(["prpc", "call", "luci-bisection.appspot.com", "luci.bisection.v1.Analyses.ListTestAnalyses"],
                  input=  json.dumps({
                    "project": "chromium",
                      "pageToken": page_token
                    }),
                    capture_output=True, text=True, check = True)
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
        # ----------------------dump failure log  + test result------------------------------------------------------ 
        for i, tf in enumerate(analysis["testFailures"]):
          if only_first_test and i > 0:
            break
          logLines, result = fetchLogLines(analysis["sampleBbid"], tf["testId"], tf["variant"])
          if logLines is None:
            continue
          # write result
          with open(makeFile(analysis["analysisId"],  f"/test-{str(i)}.json"), "w+") as f:
              s =json.dumps(result, indent=4, sort_keys=True)
              f.write(s)
          # --------------------- dump test code file   ------------------------------------------------------ 
          with open(makeFile(analysis["analysisId"], "testcode"), "w+") as f:
              # call gitiles 
              if "testMetadata" in result and "location" in result["testMetadata"] and "fileName" in result["testMetadata"]["location"]:
                filepath = result["testMetadata"]["location"]["fileName"].lstrip("/")
                print(f'https://chromium.googlesource.com/chromium/src/+log/{start_hash}/{filepath}?format=TEXT')
                repo = analysis["startCommit"]["project"]
                testcode = requests.get(f'https://chromium.googlesource.com/{repo}/+/{start_hash}/{filepath}?format=TEXT')
                decoded = base64.b64decode(testcode.content, validate=False)
                f.write(decoded.decode('utf-8'))    
          for k, v in logLines.items():
            name = k.split("/")[-1]
            with open(makeFile(analysis["analysisId"], f"/test-{str(i)}-{name}.json"), "w+") as f:
              try:
                f.write(v.decode('utf-8'))
              except Exception as e:
                print(f"failed to decode {e}")
                print(v)
        # ---------------------dump bisection results  ------------------------------------------------------ 
        with open(makeFile(analysis["analysisId"], "bisection.json"), "w+") as f:
            s =json.dumps(analysis, indent=4, sort_keys=True)
            f.write(s)
        # ---------------------dump commits  ------------------------------------------------------ 
        with open(makeFile(analysis["analysisId"], "commits.json"), "w+") as f:
            # call gitiles 
            commitDesc = requests.get(f'https://chromium.googlesource.com/chromium/src/+log/{start_hash}..{end_hash}?format=JSON&name-status=1')
            print(commitDesc.status_code)
            my_json = commitDesc.content.decode('utf8').replace("'", '"').replace(")]}\"","")
            data = json.loads(my_json)
            s =json.dumps(data, indent=4, sort_keys=True)
            f.write(s)
        # ---------------------dump commit diffs  ------------------------------------------------------ 
        if enable_diff:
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


def fetchLogLines(build_id, test_id, variant):
    ## get result id 
    result = fetchTestResult(build_id, test_id, variant)
    if result is None:
      return None, None
    result_name = result["name"]
    ## list artifacts
    artifacts = subprocess.run(["prpc", "call", "results.api.cr.dev", "luci.resultdb.v1.ResultDB.ListArtifacts"],
                  input=  json.dumps({
                    "parent": result_name,
                    }),
                    capture_output=True, text=True, check= True)
    artifacts = json.loads(artifacts.stdout)
    if 'artifacts' not in artifacts:
      print(f"no artifacts found for {result_name}")
      return None, None
    # fetch artifacts
    artifactLines = {}
    for artifact in artifacts["artifacts"]:
      artifact_name = artifact["name"]
      # fetch with fetchUrl
      max_try  = 2
      tried = 0
      while tried < max_try:
        tried += 1
        try:
          diff = requests.get(artifact["fetchUrl"])
        except Exception as e:
          print(f"failed to fetch {e} {artifact['fetchUrl']}")
          time.sleep(3)
          continue
      artifactLines[artifact_name] = diff.content
      # decode
      ## get failure log lines
      # out = subprocess.run(["prpc", "call", "results.api.cr.dev", "luci.resultdb.v1.ResultDB.ListArtifactLines"],
      #               input=  json.dumps({
      #                 "parent":artifact_name
      #                 }),
      #                 capture_output=True, text=True, check= True)
      # artifactLines[artifact_name] = json.loads(out.stdout)

    return artifactLines, result

def fetchTestResult(build_id, test_id, variant):
   input = json.dumps(
                     {
                        "invocations": ["invocations/build-" + build_id],
                        "predicate": {
                          "testIdRegexp": test_id,
                          "variant": {
                            "equals": variant
                          }
                        },
                        "readMask": {
                          "paths": ["*"]
                        }
                      }
                  )
   results = subprocess.run(["prpc", "call", "results.api.cr.dev", "luci.resultdb.v1.ResultDB.QueryTestResults"],
                  input=  input,
                    capture_output=True, text=True, check=True)
   if 'testResults' not in json.loads(results.stdout):
      print("no test result")
      print(input)
      return None
   return json.loads(results.stdout)['testResults'][0]
   

def makeFile(analysisID, name):
      filename = f'bisections2/{analysisID}/{name}'
      my_local_file = os.path.join(os.path.dirname(__file__), filename)
      os.makedirs(os.path.dirname(my_local_file), exist_ok=True)
      return filename

main()
