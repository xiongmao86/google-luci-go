#!/bin/env python3

import base64
import pathlib
import re

import vertexai
from vertexai.generative_models import GenerativeModel, Part, FinishReason
import vertexai.preview.generative_models as generative_models

def predict(prompt):
  vertexai.init(project='luci-analysis-dev', location='us-central1')
  model = GenerativeModel('gemini-1.5-flash-001')

  return model.generate_content(
      prompt,
      generation_config={
        'max_output_tokens': 8192,
        'temperature': 1,
        'top_p': 0.95,
      },
      safety_settings={
        generative_models.HarmCategory.HARM_CATEGORY_HATE_SPEECH: generative_models.HarmBlockThreshold.BLOCK_NONE,
        generative_models.HarmCategory.HARM_CATEGORY_DANGEROUS_CONTENT: generative_models.HarmBlockThreshold.BLOCK_NONE,
        generative_models.HarmCategory.HARM_CATEGORY_SEXUALLY_EXPLICIT: generative_models.HarmBlockThreshold.BLOCK_NONE,
        generative_models.HarmCategory.HARM_CATEGORY_HARASSMENT: generative_models.HarmBlockThreshold.BLOCK_NONE,
      },
  ).text

def find_culprit(bdir):
  ids = []
  prompt = ['You are a software developer trying to debug a test failure.']
  with open(bdir / 'tests') as t:
    prompt.append("Explain what these tests related to:")
    prompt.append(t.read())
  resp = predict(prompt)

  prompt.append(resp)
  prompt.append('Think step by step: how each commit may related to the test failure:')
  for c in (b / 'commits').iterdir():
    with open(c) as c:
      c = c.read()
      ids.append(re.search(r'\nChange-Id: ([a-zA-Z0-9]+)\n', c)[1])
      prompt.append(c)
  resp = predict(prompt)

  prompt.append(resp)
  prompt.append('Give the Change-Id of the most likely culprit commit concisely.')
  resp = predict(prompt)
  for cid in ids:
    if cid in resp:
      return cid

  return None

for b in pathlib.Path('bisections').iterdir():
  print(b, find_culprit(b))
