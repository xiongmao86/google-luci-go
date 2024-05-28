import base64
import vertexai
import pathlib
from vertexai.generative_models import GenerativeModel, Part, FinishReason
import vertexai.preview.generative_models as generative_models

def predict(prompt):
  generation_config = {
      'max_output_tokens': 8192,
      'temperature': 1,
      'top_p': 0.95,
  }

  safety_settings = {
      generative_models.HarmCategory.HARM_CATEGORY_HATE_SPEECH: generative_models.HarmBlockThreshold.BLOCK_MEDIUM_AND_ABOVE,
      generative_models.HarmCategory.HARM_CATEGORY_DANGEROUS_CONTENT: generative_models.HarmBlockThreshold.BLOCK_MEDIUM_AND_ABOVE,
      generative_models.HarmCategory.HARM_CATEGORY_SEXUALLY_EXPLICIT: generative_models.HarmBlockThreshold.BLOCK_MEDIUM_AND_ABOVE,
      generative_models.HarmCategory.HARM_CATEGORY_HARASSMENT: generative_models.HarmBlockThreshold.BLOCK_MEDIUM_AND_ABOVE,
  }

  vertexai.init(project='luci-analysis-dev', location='us-central1')
  model = GenerativeModel(
    'gemini-1.5-pro-001',
  )

  responses = model.generate_content(prompt,
      generation_config=generation_config,
      safety_settings=safety_settings,
      stream=True,
  )

  return ''.join(r.text for r in responses)

def main():
  for b in pathlib.Path('bisections').iterdir():
    prompt = ['You are a software developer trying to debug a test failure.']

    with open(b / 'tests') as t:
      prompt.append(f'Think step by step: which commits is most possible to responsible for the test failure:{t.read()}')
    commits = []
    for c in (b / 'commits').iterdir():
      with open(c) as c:
        prompt.append(c.read())

    resp = predict(prompt)

    prompt.append(resp)
    prompt.append('Give the Change-Id of the most likely culprit commit concisely')
    resp = predict(prompt)

    print(resp)

main()

